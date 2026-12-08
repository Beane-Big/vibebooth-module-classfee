package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// peopleClient 调用平台核心的联系人与用户资料对外接口 v1（契约见 vibebooth 仓库的 contracts/openapi.yaml）。
// 只读取当前用户的互为好友联系人，以及按已知成员 userId 批量解析头像与称呼。
type peopleClient struct {
	baseURL    string
	standalone bool
	http       *http.Client
}

type extUser struct {
	ID          int64  `json:"id"`
	Username    string `json:"username"`
	Name        string `json:"name"`
	DisplayName string `json:"displayName"`
	Photo       string `json:"photo"`
	Mutual      bool   `json:"mutual"`
}

func (u extUser) label() string {
	if s := strings.TrimSpace(u.DisplayName); s != "" {
		return s
	}
	if s := strings.TrimSpace(u.Name); s != "" {
		return s
	}
	if s := strings.TrimSpace(u.Username); s != "" {
		return s
	}
	return fmt.Sprintf("#%d", u.ID)
}

func newPeopleClient(baseURL string, standalone bool) *peopleClient {
	return &peopleClient{
		baseURL:    strings.TrimRight(baseURL, "/"),
		standalone: standalone,
		http:       &http.Client{Timeout: 3 * time.Second},
	}
}

func (c *peopleClient) MutualContacts(ctx context.Context, userID string) ([]extUser, bool) {
	if c.standalone {
		return []extUser{}, true
	}
	uid, err := strconv.ParseInt(userID, 10, 64)
	if err != nil || uid <= 0 {
		return []extUser{}, true
	}
	var list []extUser
	path := fmt.Sprintf("/api/platform/ext/v1/users/%d/contacts?mutual=1", uid)
	if err := c.get(ctx, path, &list); err != nil {
		return []extUser{}, true
	}
	if list == nil {
		list = []extUser{}
	}
	return list, false
}

func (c *peopleClient) UsersByIDs(ctx context.Context, ids []string, viewerID string) (map[string]extUser, bool) {
	out := make(map[string]extUser, len(ids))
	if c.standalone || len(ids) == 0 {
		return out, c.standalone
	}
	numIDs := make([]string, 0, len(ids))
	for _, id := range ids {
		if n, err := strconv.ParseInt(id, 10, 64); err == nil && n > 0 {
			numIDs = append(numIDs, strconv.FormatInt(n, 10))
		}
	}
	if len(numIDs) == 0 {
		return out, false
	}
	q := url.Values{}
	q.Set("ids", strings.Join(numIDs, ","))
	if vid, err := strconv.ParseInt(viewerID, 10, 64); err == nil && vid > 0 {
		q.Set("viewer", strconv.FormatInt(vid, 10))
	}
	var list []extUser
	if err := c.get(ctx, "/api/platform/ext/v1/users?"+q.Encode(), &list); err != nil {
		return out, true
	}
	for _, u := range list {
		out[strconv.FormatInt(u.ID, 10)] = u
	}
	return out, false
}

func (c *peopleClient) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("平台联系人接口返回 %s", resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
