// Package history keeps local file shares and the terminal HTTP download attempts for each file.
package history

import (
	"errors"
	"math"
	"time"
)

// ShareLimits apply to each new download link. Zero means unlimited.
type ShareLimits struct {
	LifetimeHours int64  `json:"lifetimeHours,omitzero"`
	MaxRequests   uint64 `json:"maxRequests,omitzero"`
}

// A link with one download available closes on its first successful whole-file send.
func (l ShareLimits) SingleUse() bool { return l.MaxRequests == 1 }

func (l ShareLimits) Validate() error {
	if l.LifetimeHours < 0 || l.LifetimeHours > math.MaxInt64/int64(time.Hour) {
		return errors.New("有效期超出可用的小时范围")
	}
	return nil
}

type File struct {
	Path       string      `json:"path"`
	Name       string      `json:"name"`
	Identity   string      `json:"identity"`
	Size       int64       `json:"size"`
	CreatedAt  time.Time   `json:"createdAt"`
	ModifiedAt time.Time   `json:"modifiedAt"`
	SharedAt   time.Time   `json:"sharedAt"`
	Limits     ShareLimits `json:"limits,omitzero"`
}

// ExpiresAt returns the deadline shared by all URLs of this publication.
// An unlimited lifetime has a zero deadline.
func (f File) ExpiresAt() time.Time {
	if f.Limits.LifetimeHours == 0 {
		return time.Time{}
	}
	return f.SharedAt.Add(time.Duration(f.Limits.LifetimeHours) * time.Hour)
}

// Link is the durable identity and source information for a published
// download link. A zero Link identifies an archived record.
//
// Link remains present after a link is revoked, expires, or exhausts its
// allowance. Enabled controls whether the link may accept a new request;
// the other fields keep the URL identity stable across restarts.
type Link struct {
	ID            string `json:"id"`
	Enabled       bool   `json:"enabled"`
	SampleSHA256  string `json:"sampleSHA256"`
	VolumeID      string `json:"volumeID"`
	RelativePath  string `json:"relativePath"`
	Port          uint16 `json:"port"`
	PreferredPort uint16 `json:"preferredPort"`
}

func (f File) sameVersion(other File) bool {
	return f.Path == other.Path && f.Identity == other.Identity && f.Size == other.Size &&
		f.CreatedAt.Equal(other.CreatedAt) && f.ModifiedAt.Equal(other.ModifiedAt)
}

// MatchesIdentity and MatchesSizeAndTime compare a newly opened source with
// the metadata present in a saved record.
func (f File) MatchesIdentity(current File) bool {
	return (f.Identity == "" || f.Identity == current.Identity) &&
		(f.CreatedAt.IsZero() || f.CreatedAt.Equal(current.CreatedAt))
}

func (f File) MatchesSizeAndTime(current File) bool {
	return f.Size == current.Size && (f.ModifiedAt.IsZero() || f.ModifiedAt.Equal(current.ModifiedAt))
}

type Status string

const (
	Completed      Status = "completed"
	Interrupted    Status = "interrupted"
	Stopped        Status = "stopped"
	SourceModified Status = "source_modified"
)

type Attempt struct {
	IP         string    `json:"ip"`
	UserAgent  string    `json:"userAgent"`
	StartedAt  time.Time `json:"startedAt"`
	EndedAt    time.Time `json:"endedAt"`
	BytesSent  uint64    `json:"bytesSent"`
	TotalBytes uint64    `json:"totalBytes"`
	Offset     int64     `json:"offset"` // Negative for suffix or multipart requests.
	Status     Status    `json:"status"`
}

func (a Attempt) sameClient(other Attempt) bool {
	return a.IP == other.IP && a.UserAgent == other.UserAgent
}

type Download struct {
	ID       string    `json:"id"`
	File     File      `json:"file"`
	Attempts []Attempt `json:"attempts"` // Oldest first.
	// Contiguous bytes sent from the first offset, counting overlapping retries once.
	// A standalone suffix or multipart response uses its recorded response bytes.
	CoveredBytes uint64 `json:"-"`
}

// CoveredWith includes a live or terminal attempt in the unique byte count.
func (d Download) CoveredWith(offset int64, sent uint64) uint64 {
	if len(d.Attempts) != 0 {
		if first := d.Attempts[0].Offset; first >= 0 && offset > first {
			sent += uint64(offset - first)
		}
	}
	return max(d.CoveredBytes, sent)
}

// A resume may restart inside the bytes already sent or at the next byte.
func (d *Download) coversOffset(offset int64) bool {
	if len(d.Attempts) == 0 {
		return false
	}
	first := d.Attempts[0].Offset
	return first >= 0 && offset > first && uint64(offset-first) <= d.CoveredBytes
}

type Summary struct {
	File         File
	Link         Link
	Membership   Membership
	Position     uint64 // Saved position in the section, zero until the first manual sort.
	HasRequests  bool   // Includes interrupted attempts that sent zero bytes.
	UsedRequests uint64 // Consumed from the latest link's allowance.
	Completed    uint64
	BytesSent    uint64 // Actual response bytes, including bytes sent again after a retry.
}

type fileHistory struct {
	File         File        `json:"file"`
	Link         Link        `json:"link,omitzero"`
	Membership   Membership  `json:"membership,omitzero"`
	Position     uint64      `json:"position,omitzero"`
	Downloads    []*Download `json:"downloads,omitempty"`
	UsedRequests uint64      `json:"usedRequests,omitzero"`
	completed    uint64
	bytesSent    uint64
}

func (f *fileHistory) summary() Summary {
	return Summary{
		File: f.File, Link: f.Link, Membership: f.Membership, Position: f.Position, HasRequests: len(f.Downloads) > 0,
		UsedRequests: f.UsedRequests, Completed: f.completed, BytesSent: f.bytesSent,
	}
}

// All derived counters can be rebuilt from the terminal attempts on disk.
func (f *fileHistory) count(d *Download, a Attempt) {
	f.bytesSent += a.BytesSent
	if a.Status == Completed {
		f.completed++
	}
	d.CoveredBytes = d.CoveredWith(a.Offset, a.BytesSent)
}
