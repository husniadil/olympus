package zmx

import (
	"os"
	"testing"
)

// §3.4 zmx 0.8.0 renamed start_dir to cwd and made it a file URL. The URL's
// host is whatever the shell reported, so it can be another machine's.
func TestTheDirectoryOfARowIsReadInBothForms(t *testing.T) {
	host, err := os.Hostname()
	if err != nil {
		t.Fatalf("reading the hostname: %v", err)
	}
	for _, c := range []struct {
		name string
		row  map[string]string
		want string
	}{
		{"before 0.8.0", map[string]string{"start_dir": "/repo/a%20b"}, "/repo/a%20b"},
		{"this host", map[string]string{"cwd": "file://" + host + "/repo"}, "/repo"},
		{"no host", map[string]string{"cwd": "file:///repo"}, "/repo"},
		{"localhost", map[string]string{"cwd": "file://localhost/repo"}, "/repo"},
		{"percent-encoded", map[string]string{"cwd": "file://" + host + "/dir%20a%25b"}, "/dir a%b"},
		{"a plain path", map[string]string{"cwd": "/repo"}, "/repo"},
		{"another host", map[string]string{"cwd": "file://not-" + host + "/usr/share"}, ""},
		{"not a file URL", map[string]string{"cwd": "https://example.com/repo"}, ""},
		{"undecodable", map[string]string{"cwd": "file:///repo%zz"}, ""},
		{"neither field", map[string]string{}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := rowDir(c.row); got != c.want {
				t.Errorf("rowDir(%v) = %q, want %q", c.row, got, c.want)
			}
		})
	}
}
