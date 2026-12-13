package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	tosapp "github.com/LuYifei2011/tos-app-kit/go"
	"github.com/LuYifei2011/tos-app-kit/go/files"
)

type platformCopy struct {
	*files.Handler
	client *http.Client
}

func (b platformCopy) Mkdir(r *http.Request, name string) error {
	var result struct {
		Path string `json:"path"`
		Kind string `json:"f_type"`
	}
	if err := b.post(r, "CreateFolder", map[string]any{"path": name, "type": 2, "back_up": 0}, &result); err != nil {
		return err
	}
	if result.Path != name || result.Kind != "folder" {
		return copyUnconfirmed
	}
	return nil
}

func (b platformCopy) Copy(r *http.Request, source, directory string, overwrite bool) (bool, error) {
	conflict := 3 // skip if the file appeared after the check
	if overwrite {
		conflict = 2
	}
	var task string
	err := b.post(r, "moveFiles", map[string]any{
		"paths": []string{source}, "to_path": directory, "type": 1, "on_conflict": conflict,
	}, &task)
	if err != nil {
		return false, err
	}
	if strings.TrimSpace(task) != task {
		return false, copyUnconfirmed
	}
	return task != "", nil
}

// Do not replay ambiguous writes or return raw platform errors to the UI.
func (b platformCopy) post(r *http.Request, endpoint string, payload any, result any) error {
	credentials, err := tosapp.ReadCredentials(r)
	if err != nil {
		return err
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return copyInvalid
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, "http://127.0.0.1:8181/v2/fileManage/"+endpoint, bytes.NewReader(data))
	if err != nil {
		return copyInvalid
	}
	if err := credentials.Apply(req.Header); err != nil {
		return err
	}
	users := r.CookiesNamed("userName")
	if len(users) > 1 {
		return tosapp.ErrInvalidCredentials
	}
	if len(users) == 1 {
		req.AddCookie(users[0])
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	res, err := b.client.Do(req)
	if err != nil {
		return copyUnconfirmed
	}
	defer res.Body.Close()
	switch res.StatusCode {
	case http.StatusUnauthorized:
		return &apiError{401, "SESSION_EXPIRED"}
	case http.StatusForbidden:
		return &apiError{409, "FILE_ACCESS_DENIED"}
	case http.StatusOK:
	default:
		return copyUnconfirmed
	}
	const limit = 1 << 20
	var reply struct {
		Login  *bool           `json:"is_login"`
		OK     bool            `json:"code"`
		Number int             `json:"code_num"`
		Data   json.RawMessage `json:"data"`
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || len(body) > limit || json.Unmarshal(body, &reply) != nil {
		return copyUnconfirmed
	}
	if reply.Login != nil && !*reply.Login {
		return &apiError{401, "SESSION_EXPIRED"}
	}
	switch reply.Number {
	case 24, 27, 117:
		return &apiError{401, "SESSION_EXPIRED"}
	case 90, 126:
		return &apiError{409, "FILE_ACCESS_DENIED"}
	case 34, 35, 104, 118, 120:
		return copyChanged
	case 0:
		if reply.Login != nil && reply.OK && string(reply.Data) != "null" && json.Unmarshal(reply.Data, result) == nil {
			return nil
		}
	}
	return copyUnconfirmed
}
