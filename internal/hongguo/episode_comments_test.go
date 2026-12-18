package hongguo

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
)

type capturedCommentRequest struct {
	method string
	path   string
	query  string
	header http.Header
	body   map[string]any
}

func installCommentTransport(t *testing.T, respond func(n int, req capturedCommentRequest) (*http.Response, error)) *[]capturedCommentRequest {
	t.Helper()
	isolatePlaybackSession(t)
	oldClient := httpClient
	t.Cleanup(func() { httpClient = oldClient })
	var reqs []capturedCommentRequest
	httpClient = &http.Client{Transport: signingTransport(func(req *http.Request) (*http.Response, error) {
		b, _ := io.ReadAll(req.Body)
		var body map[string]any
		_ = json.Unmarshal(b, &body)
		cr := capturedCommentRequest{method: req.Method, path: req.URL.Path, query: req.URL.RawQuery, header: req.Header.Clone(), body: body}
		reqs = append(reqs, cr)
		return respond(len(reqs), cr)
	})}
	return &reqs
}

func episodeCommentRow(id, vid, name, avatar, text string, ts, digg int, status int) string {
	b, _ := json.Marshal(map[string]any{
		"comment": map[string]any{
			"comment_id": id,
			"common": map[string]any{
				"group_id": vid, "status": status, "create_timestamp": ts,
				"content":   map[string]any{"text": text},
				"user_info": map[string]any{"base_info": map[string]any{"user_name": name, "user_avatar": avatar}},
			},
			"stat": map[string]any{"digg_count": digg},
		},
	})
	return string(b)
}

func episodeCommentsPageJSON(total int, hasMore bool, cursor string, rows ...string) string {
	return `{"code":0,"data":{"data_list":[` + strings.Join(rows, ",") +
		`],"common_list_info":{"total":` + strconv.Itoa(total) + `,"has_more":` + map[bool]string{true: "true", false: "false"}[hasMore] +
		`,"cursor":` + strconv.Quote(cursor) + `}}}`
}

func TestEpisodeCommentsRequestMappingAndPaging(t *testing.T) {
	const (
		sid = "7503745441910017049"
		vid = "7503780672947899454"
	)
	cursor := `{"session_id":"sess-1","offset":20}`
	reqs := installCommentTransport(t, func(n int, req capturedCommentRequest) (*http.Response, error) {
		if n == 1 {
			return jsonResponse(episodeCommentsPageJSON(144, true, cursor,
				episodeCommentRow("c1", vid, "观众甲", "http://p.example.com/a.jpg", "好看[爱慕]", 1700000000, 42, 1),
				episodeCommentRow("c2", "9999999999999999999", "别人", "", "别集的", 1700000001, 1, 1),
				episodeCommentRow("c3", vid, "折叠", "", "未展示", 1700000002, 1, 2),
				episodeCommentRow("c4", vid, "空", "", "   ", 1700000003, 1, 1),
			)), nil
		}
		return jsonResponse(episodeCommentsPageJSON(144, false, "",
			episodeCommentRow("c1", vid, "观众甲", "http://p.example.com/a.jpg", "好看[爱慕]", 1700000000, 42, 1),
			episodeCommentRow("c5", vid, "观众乙", "https://p.example.com/b.jpg", "第二页", 1700003600, 7, 1),
		)), nil
	})

	ep, err := Episode(context.Background(), sid, vid)
	if err != nil {
		t.Fatal(err)
	}
	if ep.Reviews.Total != 144 || len(ep.Reviews.Items) != 2 {
		t.Fatalf("total/items = %d/%d, want 144/2: %+v", ep.Reviews.Total, len(ep.Reviews.Items), ep.Reviews)
	}
	first := ep.Reviews.Items[0]
	if first.Author != "观众甲" || first.Avatar != "https://p.example.com/a.jpg" ||
		first.Content != "好看[爱慕]" || first.Likes != 42 || first.Rating != 0 ||
		!first.Time.Equal(time.Unix(1700000000, 0)) {
		t.Fatalf("unexpected first review: %+v", first)
	}
	if ep.Reviews.Items[1].Content != "第二页" {
		t.Fatalf("second page not appended (or duplicate kept): %+v", ep.Reviews.Items)
	}

	if len(*reqs) != 2 {
		t.Fatalf("requests = %d, want 2 pages", len(*reqs))
	}
	for i, r := range *reqs {
		if r.method != http.MethodPost || r.path != "/novel/commentapi/comment/list/"+vid+"/v1/" {
			t.Fatalf("request %d = %s %s", i, r.method, r.path)
		}
		if r.header.Get("Comment-Source") != "4" || r.header.Get("Server-Channel") != "18" {
			t.Fatalf("request %d headers Comment-Source=%q Server-Channel=%q", i,
				r.header.Get("Comment-Source"), r.header.Get("Server-Channel"))
		}
		for _, h := range []string{"X-Gorgon", "X-Ladon", "X-Argus", "X-SS-Req-Ticket"} {
			if r.header.Get(h) == "" {
				t.Fatalf("request %d missing signing header %s", i, h)
			}
		}
		if !strings.Contains(r.query, "device_id=") || !strings.Contains(r.query, "aid=8662") {
			t.Fatalf("request %d query missing comment signing params: %s", i, r.query)
		}
		for k, want := range map[string]any{
			"comment_source": float64(4), "server_channel": float64(18), "comment_type": float64(4),
			"group_type": float64(30), "group_id": vid, "sort": float64(1), "count": float64(20),
		} {
			if r.body[k] != want {
				t.Fatalf("request %d body[%s] = %v, want %v (body %v)", i, k, r.body[k], want, r.body)
			}
		}
		bp, _ := r.body["business_param"].(map[string]any)
		if bp["book_id"] != sid {
			t.Fatalf("request %d business_param = %v", i, r.body["business_param"])
		}
	}
	if (*reqs)[0].body["cursor"] != "" {
		t.Fatalf("first cursor = %v, want empty", (*reqs)[0].body["cursor"])
	}
	if (*reqs)[1].body["cursor"] != cursor {
		t.Fatalf("second cursor = %v, want server cursor %s", (*reqs)[1].body["cursor"], cursor)
	}
}

func TestEpisodeCommentsFailureIsNotEmptyList(t *testing.T) {
	const (
		sid = "7503745441910017049"
		vid = "7503780672947899454"
	)
	for _, tc := range []struct {
		name    string
		respond func(n int, req capturedCommentRequest) (*http.Response, error)
	}{
		{"http 500", func(n int, req capturedCommentRequest) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusInternalServerError, Header: make(http.Header),
				Body: io.NopCloser(strings.NewReader("boom"))}, nil
		}},
		{"code nonzero", func(n int, req capturedCommentRequest) (*http.Response, error) {
			return jsonResponse(`{"code":7,"data":null}`), nil
		}},
		{"invalid json", func(n int, req capturedCommentRequest) (*http.Response, error) {
			return jsonResponse(`not json`), nil
		}},
		{"transport error", func(n int, req capturedCommentRequest) (*http.Response, error) {
			return nil, errors.New("connection refused")
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			installCommentTransport(t, tc.respond)
			ep, err := Episode(context.Background(), sid, vid)
			if err == nil || ep != nil {
				t.Fatalf("ep=%+v err=%v, want unavailable error", ep, err)
			}
			if !strings.Contains(err.Error(), "接口暂不可用") {
				t.Fatalf("err = %v, want 接口暂不可用", err)
			}
		})
	}
}

func TestEpisodeCommentsLaterPageFailureKeepsFirstPage(t *testing.T) {
	const (
		sid = "7503745441910017049"
		vid = "7503780672947899454"
	)
	installCommentTransport(t, func(n int, req capturedCommentRequest) (*http.Response, error) {
		if n == 1 {
			return jsonResponse(episodeCommentsPageJSON(144, true, `{"session_id":"s","offset":20}`,
				episodeCommentRow("c1", vid, "甲", "", "第一页", 1700000000, 1, 1))), nil
		}
		return nil, errors.New("connection reset")
	})
	ep, err := Episode(context.Background(), sid, vid)
	if err != nil {
		t.Fatal(err)
	}
	if ep.Reviews.Total != 144 || len(ep.Reviews.Items) != 1 {
		t.Fatalf("unexpected: %+v", ep.Reviews)
	}
}

func TestEpisodeCommentsEmptyAndInvalid(t *testing.T) {
	const sid = "7503745441910017049"
	reqs := installCommentTransport(t, func(n int, req capturedCommentRequest) (*http.Response, error) {
		return jsonResponse(episodeCommentsPageJSON(0, false, "")), nil
	})
	ep, err := Episode(context.Background(), sid, "7503780672947899454")
	if err != nil {
		t.Fatal(err)
	}
	if ep.Reviews.Total != 0 || len(ep.Reviews.Items) != 0 {
		t.Fatalf("genuinely empty episode: %+v", ep.Reviews)
	}
	// The retired website v1_ token is not a vid and must not be requested.
	if _, err := Episode(context.Background(), sid, "v1_quDUJvnJ7_q39OqCHX35KElwS8g"); err == nil {
		t.Fatal("v1_ token accepted as vid")
	}
	if len(*reqs) != 1 {
		t.Fatalf("requests = %d, want only the valid one", len(*reqs))
	}
}
