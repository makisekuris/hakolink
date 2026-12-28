package tui

import (
	"errors"
	"net/http"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"hakolink/internal/cli"
	"hakolink/internal/history"
	"hakolink/internal/lan"
	"hakolink/internal/share"
)

func newTestServer(t *testing.T) (*share.Server, *history.Store) {
	t.Helper()
	store, err := history.Open("")
	if err != nil {
		t.Fatal(err)
	}
	server, err := share.Start(nil, 0, store)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Close(); err != nil {
			t.Error(err)
		}
	})
	return server, store
}

func newTestReceiver(t *testing.T, settings cli.LinkSettings) *model {
	t.Helper()
	server, _ := newTestServer(t)
	receiver, err := NewReceiver(server, t.TempDir(), settings, nil, false)
	if err != nil {
		t.Fatal(err)
	}
	return receiver.(*model)
}

func TestReceiveLinkKeys(t *testing.T) {
	m := newTestReceiver(t, cli.LinkSettings{Lifetime: share.ReceiveLinkLifetime})
	server, directory := m.server, m.directory
	first := m.state.LinkPath
	url := server.Links(first)[0].URL
	if !strings.Contains(m.View().Content, url) || m.state.ExpiresAt.IsZero() ||
		m.state.MaxBytes != min(share.ReceiveDefaultMaxBytes, m.space.MaxFileBytes()) {
		t.Fatalf("initial link %s has unexpected settings or view: %+v", url, m.state)
	}
	press := func(code rune) tea.Cmd {
		_, cmd := m.Update(tea.KeyPressMsg{Code: code})
		return cmd
	}
	if cmd := press('n'); cmd != nil || m.form == nil || len(server.ReceiveSnapshot()) != 1 {
		t.Fatal("n did not open the form while keeping the initial link")
	}
	press(tea.KeyEscape)
	if cmd := press('y'); cmd == nil || cmd() != tea.SetClipboard(url)() {
		t.Fatal("y did not copy the complete selected URL")
	}
	client := http.Client{Timeout: time.Second}
	upload := func(name string) {
		t.Helper()
		resp, err := client.Post(url+"?name="+name, "application/octet-stream", strings.NewReader("sample"))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("receive upload returned %d", resp.StatusCode)
		}
	}
	upload("first.txt")
	press('n')
	m.Update(tea.PasteMsg{Content: "never"})
	viewText := func() string { return strings.ReplaceAll(ansi.Strip(m.View().Content), "\n", "") }
	if !strings.Contains(viewText(), share.ReceiveNoExpiryNotice) {
		t.Fatal("the creation form did not explain the risk before opening a link without expiry")
	}
	press(tea.KeyTab)
	m.Update(tea.KeyPressMsg{Code: '1', Text: "1"})
	open := press(tea.KeyEnter)
	if open == nil || press(tea.KeyEnter) != nil {
		t.Fatal("expected exactly one pending open command")
	}
	m.Update(open())
	second := m.state.LinkPath
	if second == "" || second == first || m.state.Status != share.ReceiveOpen ||
		m.state.MaxBytes != 1<<20 || !m.state.ExpiresAt.IsZero() ||
		!strings.Contains(viewText(), share.ReceiveNoExpiryNotice) || strings.Contains(viewText(), "剩余") ||
		len(m.state.Files) != 0 || strings.Contains(viewText(), "first.txt") {
		t.Fatalf("new link, upload or expiry display: %+v, %s", m.state, viewText())
	}
	press(tea.KeyLeft)
	if m.state.LinkPath != first || !strings.Contains(viewText(), url) ||
		len(m.state.Files) != 1 || !strings.Contains(viewText(), "first.txt") {
		t.Fatal("selecting the first session did not restore its URL and upload")
	}
	press(tea.KeyRight)
	press('c')
	if len(server.Links(second)) != 0 || len(server.Links(first)) == 0 ||
		!strings.Contains(viewText(), "已关闭") || strings.Contains(viewText(), second) {
		t.Fatal("c did not revoke only the selected link")
	}
	upload("after-close.txt")
	m.Update(tickMsg{})
	if len(m.state.Files) != 0 || m.state.Status != share.ReceiveRevoked {
		t.Fatal("closing a link mixed records from another session or reopened it")
	}
	press(tea.KeyLeft)
	if len(m.state.Files) != 2 || m.state.Files[0].Name != "after-close.txt" {
		t.Fatal("closing a link disrupted the other session's upload or reopened the closed link")
	}
	press(tea.KeyRight)
	press('n')
	if m.form.values[lifetimeField] != "never" || m.form.values[maxMiBField] != "1" {
		t.Fatalf("new form did not remember the submitted settings: %+v", m.form)
	}
	m.Update(tea.PasteMsg{Content: "1ns"})
	m.Update(press(tea.KeyEnter)())
	if cmd := press('y'); cmd != nil || !strings.Contains(m.View().Content, "已到期") {
		t.Fatal("copied a stale URL or failed to display expiry")
	}
	m.directory = filepath.Join(directory, "missing")
	press('n')
	m.Update(tea.PasteMsg{Content: "30m"})
	m.Update(press(tea.KeyEnter)())
	if !strings.Contains(m.View().Content, "开启接收链接失败") || m.state.Status == share.ReceiveOpen {
		t.Fatal("did not report the unavailable receive directory")
	}
	m.directory = directory
	m.Update(press(tea.KeyEnter)())
	if m.state.Status != share.ReceiveOpen || strings.Contains(m.View().Content, "开启接收链接失败") {
		t.Fatal("could not retry opening the link")
	}
	for _, key := range []tea.KeyPressMsg{{Code: 'q'}, {Code: 'c', Mod: tea.ModCtrl}} {
		_, cmd := m.Update(key)
		if cmd == nil {
			t.Fatalf("%s did not quit", key)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Fatalf("%s did not return a quit message", key)
		}
	}
}

func TestCustomReceiveKey(t *testing.T) {
	settings, err := cli.ParseLinkSettings("30m", "2", "Ab09")
	if err != nil {
		t.Fatal(err)
	}
	m := newTestReceiver(t, settings)
	if m.state.LinkPath != "/r/Ab09" {
		t.Fatalf("initial link path = %q", m.state.LinkPath)
	}
	press := func(code rune) tea.Cmd {
		_, cmd := m.Update(tea.KeyPressMsg{Code: code})
		return cmd
	}
	submit := func() {
		t.Helper()
		cmd := press(tea.KeyEnter)
		if cmd == nil {
			t.Fatalf("Enter did not submit the form: %+v", m.form)
		}
		m.Update(cmd())
	}
	press('n')
	m.Update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	if !strings.Contains(m.View().Content, "› 接收码") {
		t.Fatal("Shift+Tab from the lifetime field did not focus the key")
	}
	for _, label := range []string{"有效期", "单文件上限", "接收码"} {
		press(tea.KeyTab)
		if !strings.Contains(m.View().Content, "› "+label) {
			t.Fatalf("Tab did not focus %s", label)
		}
	}
	m.Update(tea.PasteMsg{Content: "ab0!"})
	if cmd := press(tea.KeyEnter); cmd != nil || m.form.issue == "" || !strings.Contains(m.View().Content, m.form.issue) {
		t.Fatal("malformed key was not flagged in the form before opening")
	}
	clearField := tea.KeyPressMsg{Code: 'u', Mod: tea.ModCtrl}
	m.Update(clearField)
	m.Update(tea.PasteMsg{Content: "Ab09"})
	submit()
	if m.form == nil || m.form.issue == "" || !strings.Contains(m.View().Content, m.form.issue) ||
		m.form.values[keyField] != "Ab09" || len(m.sessions) != 1 {
		t.Fatalf("duplicate key should leave the form open for correction: %+v", m.form)
	}
	m.Update(clearField)
	m.Update(tea.PasteMsg{Content: "aB09"})
	submit()
	if m.form != nil || m.state.LinkPath != "/r/aB09" || len(m.sessions) != 2 {
		t.Fatalf("retry with a distinct key returned %q, form %+v", m.state.LinkPath, m.form)
	}
	press('n')
	if m.form.values[keyField] != "" {
		t.Fatalf("next form retained the previous key %q", m.form.values[keyField])
	}
	submit()
	if m.form != nil || len(m.sessions) != 3 {
		t.Fatal("leaving the key blank did not open an additional link")
	}
}

func TestRateUsesFileIDAndElapsedSampleTime(t *testing.T) {
	start := time.Now()
	files := []share.ReceivedFile{
		{ID: 1, Name: "same", Status: share.ReceiveActive, StartedAt: start, Bytes: 1000, Total: 4000},
		{ID: 2, Name: "same", Status: share.ReceiveActive, StartedAt: start, Bytes: 400, Total: -1},
	}
	m := model{screen: screen{width: 100}, sessions: []share.ReceiveSession{
		{Files: files}, {Files: []share.ReceivedFile{
			{ID: 3, Name: "same", Status: share.ReceiveActive, StartedAt: start, Bytes: 200, Total: 600},
		}},
	}}
	m.state = m.sessions[0]
	m.sampleActive(start.Add(2 * time.Second))
	if m.active[1].bytesPerSecond != 500 || m.active[2].bytesPerSecond != 200 || m.active[3].bytesPerSecond != 100 {
		t.Fatalf("rates from first observation = %v", m.active)
	}
	files[0].Bytes += 600
	files[0], files[1] = files[1], files[0]
	m.sampleActive(start.Add(5 * time.Second))
	if m.active[1].bytesPerSecond != 200 || m.active[2].bytesPerSecond != 0 {
		t.Fatalf("rates after a 3s interval and reordering = %v", m.active)
	}
	m.layoutFiles()
	text := ansi.Strip(strings.Join(m.files, "\n"))
	if !strings.Contains(text, "40%   实时 200 B/s") || !strings.Contains(text, "总大小未知）   实时 0 B/s") {
		t.Errorf("active progress:\n%s", text)
	}
	file := &files[1]
	file.Status, file.Bytes, file.FinishedAt = share.ReceiveSaved, 4000, start.Add(8*time.Second)
	file.Directory, file.SavedName = t.TempDir(), "same (1)"
	m.sampleActive(start.Add(time.Minute))
	m.layoutFiles()
	text = ansi.Strip(strings.Join(m.files, "\n"))
	if _, ok := m.active[1]; ok || !strings.Contains(text, "100%   平均 500 B/s") ||
		!strings.Contains(strings.ReplaceAll(text, "\n", ""), filepath.Join(file.Directory, file.SavedName)) {
		t.Errorf("saved transfer a minute after it started:\n%s", text)
	}
	if got := progress(share.ReceivedFile{Total: 0, Status: share.ReceiveSaved}); !strings.Contains(got, "0 B / 0 B  100%") {
		t.Errorf("empty file progress = %q", got)
	}
}

func TestLinkFormSpacePreview(t *testing.T) {
	m := model{
		screen: screen{width: 140, height: 18}, space: share.ReceiveSpace{Available: 100 << 20, Total: 500 << 20},
		form: &linkForm{},
	}
	m.form.values[lifetimeField] = "10m"
	for _, tc := range []struct {
		maxMiB string
		style  ansi.Style
	}{
		{"80", nil}, {"81", warning}, {"90", warning}, {"91", failed}, {"101", failed},
	} {
		m.form.values[maxMiBField] = tc.maxMiB
		m.layoutHeader()
		view := m.View().Content
		if !strings.Contains(view, "可用 100.0 MiB / 总容量 500.0 MiB") {
			t.Fatal("form omitted volume capacity")
		}
		found := false
		for _, line := range m.header {
			plain := ansi.Strip(line)
			if strings.HasPrefix(plain, "单文件上限  ") {
				found = true
				if line != tc.style.Styled(plain) || !strings.Contains(plain, tc.maxMiB+".0%") {
					t.Errorf("limit %s MiB rendered as %q", tc.maxMiB, line)
				}
			}
		}
		if !found {
			t.Fatalf("preview missing for %s MiB", tc.maxMiB)
		}
	}
	settings, err := cli.ParseLinkSettings("2h", "auto", "")
	if err != nil || settings.Lifetime != 2*time.Hour || settings.MaxBytes != 0 {
		t.Fatalf("automatic settings = %+v, %v", settings, err)
	}
	for _, tc := range []struct {
		available uint64
		want      int64
	}{{1234, 1234}, {20 << 30, share.ReceiveDefaultMaxBytes}} {
		got, err := cli.FileLimit(settings.MaxBytes, share.ReceiveSpace{Available: tc.available})
		if err != nil || got != tc.want {
			t.Errorf("auto with %d available = %d, %v", tc.available, got, err)
		}
	}
	m.form.values[maxMiBField], m.space.Available = "auto", 0
	m.layoutHeader()
	if _, err := cli.FileLimit(settings.MaxBytes, m.space); err == nil || !strings.Contains(err.Error(), "没有可用空间") ||
		!strings.Contains(m.View().Content, err.Error()) {
		t.Fatal("full volume did not explain why auto cannot open a link")
	}
}

func TestScrollWrappedLinksAndFileDetails(t *testing.T) {
	url := "http://192.168.10.210:54678/r/AbCd"
	m := model{
		directory:    "/inbox",
		networkIssue: errors.New("en0\x1b[2J"),
		screen: screen{links: []share.Link{
			{Network: lan.Address{Label: "无线\x1b]52;c;check\a", Prefix: netip.MustParsePrefix("192.168.10.210/24")}, URL: url},
			{Network: lan.Loopback(), URL: "http://127.0.0.1:54678/r/AbCd"},
		}},
		state: share.ReceiveSession{
			LinkPath: "/r/AbCd", ExpiresAt: time.Now().Add(share.ReceiveLinkLifetime), Status: share.ReceiveOpen,
			Files: []share.ReceivedFile{{
				Name: "测试🧑‍💻\u202e.txt", IP: "192.168.10.9", Total: -1, Bytes: 456,
				Status: share.ReceiveFailed, Error: "disk\rfull\u009b", StartedAt: time.Now(),
			}},
		},
	}
	m.setLinks(m.links)
	m.Update(tea.WindowSizeMsg{Width: 20, Height: 5})
	header := ansi.Strip(strings.Join(m.header, "\n"))
	if strings.Contains(header, "127.0.0.1:54678/r/AbCd") ||
		!strings.Contains(header, "a 展开其他地址（1）") {
		t.Fatalf("default link view did not collapse the loopback address: %q", header)
	}
	m.Update(tea.KeyPressMsg{Code: 'a'})
	var all strings.Builder
	for {
		view := m.View()
		lines := strings.Split(view.Content, "\n")
		if !view.AltScreen || len(lines) != 5 {
			t.Fatalf("view size = %d lines, alternate screen = %v", len(lines), view.AltScreen)
		}
		for _, line := range lines {
			if ansi.StringWidth(line) > 20 || strings.ContainsAny(line, "\r\a\u009b\u202e") ||
				strings.Contains(line, "\x1b[2J") || strings.Contains(line, "\x1b]") {
				t.Fatalf("unbounded or unsafe line %q", line)
			}
		}
		all.WriteString(ansi.Strip(lines[0]))
		if m.offset == m.maxOffset() {
			all.WriteString(ansi.Strip(strings.Join(lines[1:4], "")))
			break
		}
		m.Update(tea.KeyPressMsg{Code: tea.KeyDown})
	}
	for _, want := range []string{"HakoLink", url, "127.0.0.1:54678/r/AbCd", "192.168.10.9", "测试🧑‍💻�.txt", "disk�full�"} {
		if !strings.Contains(all.String(), want) {
			t.Errorf("vertical scrolling did not reach %q:\n%s", want, all.String())
		}
	}
	if strings.Contains(all.String(), "%") {
		t.Error("unknown content length displayed a percentage")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	if m.selected != 1 || !strings.Contains(m.View().Content, "仅本机") {
		t.Fatal("switching networks did not reveal the selected link")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyHome})
	if m.offset != 0 {
		t.Fatal("Home did not scroll to the top")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyPgDown})
	if m.offset != m.pageSize() {
		t.Fatal("Page Down did not advance a page")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyEnd})
	m.Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	if m.offset != 0 || !strings.Contains(m.View().Content, url) {
		t.Fatal("resizing left the view scrolled past the body")
	}
}

func TestOtherAddressesCollapseSelection(t *testing.T) {
	primary := share.Link{
		Network: lan.Address{
			Prefix:    netip.MustParsePrefix("192.168.10.210/24"),
			Interface: "en0",
			Label:     "Wi-Fi",
		},
		URL: "http://192.168.10.210:54678/r/AbCd",
	}
	virtual := share.Link{
		Network: lan.Address{
			Prefix:    netip.MustParsePrefix("10.0.0.2/8"),
			Interface: "utun2",
			Label:     "utun2",
		},
		URL: "http://10.0.0.2:54678/r/AbCd",
	}
	loopback := share.Link{Network: lan.Loopback(), URL: "http://127.0.0.1:54678/r/AbCd"}
	m := model{
		screen: screen{width: 100, height: 20,
			links: []share.Link{virtual, primary, loopback}},
		state: share.ReceiveSession{Status: share.ReceiveOpen, MaxBytes: 1},
	}
	m.setLinks(m.links)
	m.layoutHeader()
	plain := ansi.Strip(m.View().Content)
	if !strings.Contains(plain, primary.URL) || strings.Contains(plain, virtual.URL) || strings.Contains(plain, loopback.URL) ||
		!strings.Contains(plain, "a 展开其他地址（2）") {
		t.Fatalf("unexpected collapsed links view:\n%s", plain)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	m.Update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	if m.selected != 0 {
		t.Fatalf("collapsed navigation selected hidden link: %d", m.selected)
	}
	m.Update(tea.KeyPressMsg{Code: 'a'})
	plain = ansi.Strip(m.View().Content)
	if !m.showOther || !strings.Contains(plain, virtual.URL) || !strings.Contains(plain, loopback.URL) {
		t.Fatal("a did not expand other addresses")
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	if m.selected != 2 {
		t.Fatalf("Tab selected %d; want the second other address", m.selected)
	}
	m.Update(tea.KeyPressMsg{Code: 'a'})
	if m.showOther || m.selected != 0 || len(m.visibleLinks()) != 1 ||
		strings.Contains(ansi.Strip(m.View().Content), loopback.URL) {
		t.Fatalf("collapse left an invalid selection: expanded=%v selected=%d visible=%d\n%s",
			m.showOther, m.selected, len(m.visibleLinks()), ansi.Strip(m.View().Content))
	}
}

func TestCopyUsesSelectedVisibleLink(t *testing.T) {
	m := newTestReceiver(t, cli.LinkSettings{Lifetime: share.ReceiveLinkLifetime})
	live := m.server.Links(m.state.LinkPath)
	if len(live) != 1 {
		t.Fatalf("server links = %+v; want one localhost link", live)
	}
	// The synthetic LAN link is visible first, while the live loopback link
	// appears second only after expansion. The server still returns the live
	// link at raw index zero.
	m.setLinks([]share.Link{
		{Network: lan.Address{
			Prefix:    netip.MustParsePrefix("192.168.10.210/24"),
			Interface: "en0",
			Label:     "Wi-Fi",
		}, URL: "http://192.168.10.210:54678/r/AbCd"},
		live[0],
	})
	m.layoutHeader()
	m.Update(tea.KeyPressMsg{Code: 'a'})
	m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	if m.selected != 1 {
		t.Fatalf("selected visible link = %d; want 1", m.selected)
	}
	_, cmd := m.Update(tea.KeyPressMsg{Code: 'y'})
	if cmd == nil || cmd() != tea.SetClipboard(live[0].URL)() {
		t.Fatalf("copy command did not use selected visible URL: selected=%d, links=%+v", m.selected, m.links)
	}
	m.Update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
	_, cmd = m.Update(tea.KeyPressMsg{Code: 'y'})
	if cmd != nil {
		t.Fatal("copy unexpectedly succeeded for a stale synthetic link")
	}
}
