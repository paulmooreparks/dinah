package statefile

import "sync"

// File serializes one process-local state file independently of other files.
// Its owner must share one instance among all users of that path and must not
// mix these methods with package-level Read or Write on the same path. Files
// shared with another process still use ReadShared and Update instead.
// The replacement and crash-recovery protocol is the same as Write.
type File struct {
	path string
	mu   sync.Mutex
}

func NewFile(path string) *File { return &File{path: path} }
func (f *File) Path() string    { return f.path }
func (f *File) Read() ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return read(f.path)
}
func (f *File) Write(data []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	return write(f.path, data, nil, nil)
}
