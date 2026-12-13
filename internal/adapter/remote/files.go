package remote

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"strings"
)

func prepare(args []string, stdin io.Reader) ([]string, map[string][]byte, map[string]string, []byte, error) {
	out := append([]string{}, args...)
	uploads := map[string][]byte{}
	originals := map[string]string{}
	var input []byte
	for i, a := range out {
		flag, val, eq := strings.Cut(a, "=")
		if !eq {
			flag = a
			if i+1 < len(out) {
				val = out[i+1]
			}
		}
		switch flag {
		case "--file", "--text-file", "--better-text-file", "--avatar":
			if val == "" {
				return nil, nil, nil, nil, errors.New("missing file path")
			}
			var b []byte
			var e error
			if val == "-" {
				if stdin == nil {
					return nil, nil, nil, nil, errors.New("stdin is unavailable")
				}
				b, e = io.ReadAll(io.LimitReader(stdin, maxFile+1))
			} else {
				var f *os.File
				f, e = os.Open(val)
				if e == nil {
					b, e = io.ReadAll(io.LimitReader(f, maxFile+1))
					f.Close()
				}
			}
			if e != nil {
				return nil, nil, nil, nil, e
			}
			if len(b) > maxFile {
				return nil, nil, nil, nil, errors.New("input file exceeds 16 MiB remote limit")
			}
			marker := "@a2h-upload-" + string(rune('a'+i))
			uploads[marker] = b
			originals[marker] = val
			if eq {
				out[i] = flag + "=" + marker
			} else {
				out[i+1] = marker
			}
		case "--output":
			if eq {
				out[i] = flag + "=" + remoteOutput
			} else if i+1 < len(out) {
				out[i+1] = remoteOutput
			}
		}
	}
	return out, uploads, originals, input, nil
}
func replacePath(b []byte, from, to string) []byte {
	quotedFrom, _ := json.Marshal(from)
	quotedTo, _ := json.Marshal(to)
	b = bytes.ReplaceAll(b, quotedFrom[1:len(quotedFrom)-1], quotedTo[1:len(quotedTo)-1])
	return bytes.ReplaceAll(b, []byte(from), []byte(to))
}
func outputPath(args []string) string {
	for i, a := range args {
		if a == "--output" && i+1 < len(args) {
			return args[i+1]
		}
		if strings.HasPrefix(a, "--output=") {
			return strings.TrimPrefix(a, "--output=")
		}
	}
	return ""
}
