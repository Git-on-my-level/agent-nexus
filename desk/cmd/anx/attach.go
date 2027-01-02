package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
)

// Local copies of the server limits, so a bad file fails before any upload.
const (
	maxImageBytes = 4 << 20
	maxImages     = 6
)

type imageArg struct{ path, caption, role string }
type imageArgs []imageArg

// add parses path[:caption]. A path can contain colons itself, so the
// shortest prefix that names a file is the path.
func (l *imageArgs) add(v string) error {
	isFile := func(p string) bool {
		info, err := os.Stat(p)
		return err == nil && !info.IsDir()
	}
	if isFile(v) {
		*l = append(*l, imageArg{path: v})
		return nil
	}
	for i, c := range v {
		if c == ':' && isFile(v[:i]) {
			*l = append(*l, imageArg{path: v[:i], caption: v[i+1:]})
			return nil
		}
	}
	return fmt.Errorf("image not found: %s", v)
}

// role labels the image given just before it.
func (l *imageArgs) role(v string) error {
	if len(*l) == 0 {
		return errors.New("--image-role must follow an --image")
	}
	if v != "before" && v != "after" && v != "screen" {
		return errors.New("--image-role must be before, after or screen")
	}
	(*l)[len(*l)-1].role = v
	return nil
}

// take removes image flags from anywhere after the ask command. Other
// arguments stay as they are, so a body may still begin with a dash.
func (l *imageArgs) take(args []string) (rest []string, err error) {
	for i := 0; i < len(args); i++ {
		name, value, inline := strings.Cut(args[i], "=")
		var set func(string) error
		switch name {
		case "--image", "-image":
			set = l.add
		case "--image-role", "-image-role":
			set = l.role
		default:
			rest = append(rest, args[i])
			continue
		}
		if !inline {
			if i++; i == len(args) {
				return nil, errors.New(name + " needs a value")
			}
			value = args[i]
		}
		if err = set(value); err != nil {
			return nil, err
		}
	}
	return rest, nil
}

func readImage(path string) ([]byte, string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxImageBytes+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) > maxImageBytes {
		return nil, "", fmt.Errorf("%s is larger than 4 MiB", path)
	}
	kind := http.DetectContentType(data)
	if kind != "image/png" && kind != "image/jpeg" && kind != "image/webp" {
		return nil, "", fmt.Errorf("%s is not a PNG, JPEG or WebP image", path)
	}
	return data, kind, nil
}

// uploadAll checks every file before sending the first one. It returns
// attachment refs in the order given.
func (c deskClient) uploadAll(images imageArgs) ([]any, error) {
	type file struct {
		data []byte
		kind string
	}
	var files []file
	for _, img := range images {
		data, kind, err := readImage(img.path)
		if err != nil {
			return nil, err
		}
		files = append(files, file{data, kind})
	}
	refs := []any{}
	for i, img := range images {
		raw, err := c.roundTrip("POST", "/attachments", files[i].kind, bytes.NewReader(files[i].data))
		if err != nil {
			return nil, fmt.Errorf("upload %s: %w", img.path, err)
		}
		var stored struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(raw, &stored) != nil || stored.ID == "" {
			return nil, fmt.Errorf("upload %s: unreadable answer", img.path)
		}
		ref := map[string]any{"id": stored.ID}
		if img.caption != "" {
			ref["caption"] = img.caption
		}
		if img.role != "" {
			ref["role"] = img.role
		}
		refs = append(refs, ref)
	}
	return refs, nil
}

// attach uploads images and adds them after any attachments in the payload.
func (c deskClient) attach(payload map[string]any, images imageArgs) error {
	if len(images) == 0 {
		return nil
	}
	var refs []any
	if given := payload["attachments"]; given != nil {
		var ok bool
		if refs, ok = given.([]any); !ok {
			return errors.New("attachments must be an array")
		}
	}
	if len(refs)+len(images) > maxImages {
		return fmt.Errorf("at most %d images per ask", maxImages)
	}
	added, err := c.uploadAll(images)
	if err == nil {
		payload["attachments"] = append(refs, added...)
	}
	return err
}

// attachPaths lets an MCP caller name local image files. Each entry with a
// path is uploaded and replaced by its stored id, in place.
func (c deskClient) attachPaths(args map[string]any) error {
	list, ok := args["attachments"].([]any)
	if !ok {
		return nil
	}
	if len(list) > maxImages {
		return fmt.Errorf("at most %d images per ask", maxImages)
	}
	var images imageArgs
	var at []int
	for i, v := range list {
		ref, _ := v.(map[string]any)
		if _, given := ref["path"]; !given {
			continue
		}
		path, _ := ref["path"].(string)
		if path == "" || ref["id"] != nil {
			return fmt.Errorf("attachments[%d]: give either id or path", i)
		}
		images = append(images, imageArg{path: path})
		at = append(at, i)
	}
	stored, err := c.uploadAll(images)
	if err != nil {
		return err
	}
	for n, i := range at {
		ref := list[i].(map[string]any)
		delete(ref, "path")
		ref["id"] = stored[n].(map[string]any)["id"]
	}
	return nil
}
