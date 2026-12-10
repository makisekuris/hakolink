package share

import "golang.org/x/sys/unix"

func receiveFilesystemSpace(directory string) (ReceiveSpace, error) {
	var stat unix.Statfs_t
	if err := unix.Statfs(directory, &stat); err != nil {
		return ReceiveSpace{}, err
	}
	return receiveSpaceFromBlocks(stat.Bavail, stat.Blocks, uint64(stat.Bsize))
}
