package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"
)

type checkpoint struct {
	Cursor int64          `json:"cursor"`
	Day    string         `json:"day"`
	Counts map[string]int `json:"counts"`
	// Last event counted toward the daily limit. Its retries are free, so an
	// outage in the handler cannot use up the limit and skip the event.
	Counted int64 `json:"counted,omitempty"`
}

func (c checkpoint) save(name string) error {
	if name == "" {
		return nil
	}
	f, err := os.CreateTemp(filepath.Dir(name), ".anx-cursor-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = json.NewEncoder(f).Encode(c); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), name)
}

func (c deskClient) listen(argv []string, out, errOut io.Writer) error {
	continuous := argv[0] == "listen"
	fs := flag.NewFlagSet(argv[0], flag.ContinueOnError)
	fs.SetOutput(errOut)
	after := fs.String("after", "", "exclusive event cursor")
	wait := fs.Duration("wait", 0, "long poll duration")
	var file, command string
	cap := 100
	if continuous {
		*wait = 30 * time.Second
		fs.StringVar(&file, "cursor-file", "", "persist the cursor and daily counts")
		fs.StringVar(&command, "exec", "", "run command with one event on stdin")
		fs.IntVar(&cap, "max-per-thread-day", cap, "daily limit per thread")
	}
	if err := fs.Parse(argv[1:]); err != nil {
		return err
	}
	if fs.NArg() != 0 || cap < 1 || *wait < 0 || *wait > 30*time.Second {
		return errors.New(usage)
	}
	state := checkpoint{}
	if file != "" {
		raw, err := os.ReadFile(file)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		if err == nil {
			if json.Unmarshal(raw, &state) != nil || state.Cursor < 0 {
				return errors.New("invalid cursor file")
			}
			if *after == "" {
				*after = strconv.FormatInt(state.Cursor, 10)
			}
		}
	}
	if *after != "" {
		n, err := strconv.ParseInt(*after, 10, 64)
		if err != nil || n < 0 {
			return errors.New("invalid --after")
		}
		state.Cursor = n
	}
	backoff := time.Second
	for {
		q := url.Values{"wait": {wait.String()}}
		if *after != "" {
			q.Set("after", *after)
		}
		path := "/events?" + q.Encode()
		if !continuous {
			return c.send("GET", path, nil, out, true)
		}
		var buf bytes.Buffer
		err := c.send("GET", path, nil, &buf, true)
		var page struct {
			Events   []json.RawMessage `json:"events"`
			Next     *int64            `json:"next_cursor"`
			NextPoll int               `json:"next_poll_ms"`
		}
		if err == nil {
			if json.Unmarshal(buf.Bytes(), &page) != nil || page.Next == nil || *page.Next < state.Cursor {
				return errors.New("invalid events page")
			}
			for _, raw := range page.Events {
				var event struct {
					Seq    int64  `json:"seq"`
					Thread string `json:"thread_id"`
				}
				if json.Unmarshal(raw, &event) != nil || event.Thread == "" || event.Seq <= state.Cursor || event.Seq > *page.Next {
					return errors.New("invalid event")
				}
				day := time.Now().UTC().Format(time.DateOnly)
				if day != state.Day || state.Counts == nil {
					state.Day = day
					state.Counts = map[string]int{}
				}
				retry := event.Seq == state.Counted
				if !retry && state.Counts[event.Thread] >= cap {
					fmt.Fprintf(errOut, "daily limit reached for thread %s, skipping event %d\n", event.Thread, event.Seq)
				} else {
					if !retry {
						state.Counts[event.Thread]++
						state.Counted = event.Seq
					}
					if command == "" {
						if err := json.NewEncoder(out).Encode(raw); err != nil {
							return err
						}
					} else {
						// Save the count before starting a child. A failed child leaves
						// the cursor on the preceding successfully processed event.
						if err := state.save(file); err != nil {
							return err
						}
						cmd := exec.Command("sh", "-c", command)
						cmd.Stdin = bytes.NewReader(raw)
						cmd.Stdout, cmd.Stderr = out, errOut
						if err = cmd.Run(); err != nil {
							break
						}
					}
				}
				state.Cursor = event.Seq
				*after = strconv.FormatInt(state.Cursor, 10)
				if err := state.save(file); err != nil {
					return err
				}
			}
		}
		if err != nil {
			var se *statusError
			if errors.As(err, &se) && se.code >= 400 && se.code < 500 {
				return err
			}
			fmt.Fprintln(errOut, err)
			time.Sleep(backoff)
			backoff = min(30*time.Second, backoff*2)
			continue
		}
		backoff = time.Second
		if *after == "" || state.Cursor != *page.Next {
			state.Cursor = *page.Next
			*after = strconv.FormatInt(state.Cursor, 10)
			if err := state.save(file); err != nil {
				return err
			}
		}
		if len(page.Events) == 0 && *wait == 0 {
			time.Sleep(time.Duration(max(1000, page.NextPoll)) * time.Millisecond)
		}
	}
}
