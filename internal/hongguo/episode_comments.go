package hongguo

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Episode comments come from the app's comment API — the same endpoint
// and signing as danmaku (danmaku.go), with the episode-comment business
// parameters (comment_source 4, server_channel 18, comment_type 4)
// instead of the danmaku ones (601/1000/20). Every episode has them,
// unlike the website, which only ever showed its preview episodes; the
// website's v1_ player tokens and ErrLocked are retired. A failure says
// the interface is unavailable and never reads as an episode without
// comments.
const (
	episodeCommentSource  = 4
	episodeCommentChannel = 18
	episodeCommentType    = 4
	episodeCommentPage    = 20
	// episodeCommentMaxPages bounds paging: the UI lists what it is
	// given, and an episode can carry tens of thousands of comments.
	episodeCommentMaxPages = 3
)

var errEpisodeCommentsUnavailable = errors.New("分集评论接口暂不可用，请稍后重试")

// Episode loads an episode's comments from the app comment API, paging
// with the server-issued cursor up to episodeCommentMaxPages pages. A
// later page failing keeps the comments already in hand; the first page
// failing is an error, never an empty list.
func Episode(ctx context.Context, seriesID, vid string) (*EpisodeInfo, error) {
	if !seriesIDPattern.MatchString(seriesID) || !vidPattern.MatchString(strings.TrimSpace(vid)) {
		return nil, errors.New("剧集编号无效")
	}
	vid = strings.TrimSpace(vid)
	calibrateServerClock(ctx)
	var items []Review
	seen := map[string]bool{}
	total := 0
	cursor := ""
	for page := 0; page < episodeCommentMaxPages; page++ {
		p, err := requestEpisodeComments(ctx, seriesID, vid, cursor)
		if err != nil {
			if len(items) > 0 {
				break
			}
			return nil, err
		}
		pageItems, pageTotal, next, hasMore := parseEpisodeComments(p, vid)
		total = max(total, pageTotal)
		for _, it := range pageItems {
			k := it.id
			if k == "" {
				k = it.review.Author + "|" + it.review.Content + "|" + it.review.Time.Format(time.RFC3339)
			}
			if !seen[k] {
				seen[k] = true
				items = append(items, it.review)
			}
		}
		if !hasMore || next == "" || next == cursor || len(pageItems) == 0 {
			break
		}
		if total > 0 && len(items) >= total {
			break
		}
		cursor = next
	}
	return &EpisodeInfo{Reviews: Reviews{Total: max(total, len(items)), Items: items}}, nil
}

func requestEpisodeComments(ctx context.Context, seriesID, vid, cursor string) (*episodeCommentsPage, error) {
	body, _ := json.Marshal(map[string]any{
		"comment_source": episodeCommentSource, "server_channel": episodeCommentChannel,
		"group_id": vid, "group_type": 30, "comment_type": episodeCommentType,
		"sort": 1, "count": episodeCommentPage, "cursor": cursor, "aid": 8662, "compliance_status": 0,
		"business_param": map[string]any{"book_id": seriesID},
	})
	b, err := requestCommentList(ctx, vid, episodeCommentSource, episodeCommentChannel, body)
	if err != nil {
		return nil, fmt.Errorf("%w：%v", errEpisodeCommentsUnavailable, err)
	}
	var p episodeCommentsPage
	if json.Unmarshal(b, &p) != nil {
		return nil, errEpisodeCommentsUnavailable
	}
	if c := strings.Trim(string(p.Code), `"`); c != "0" || p.Data == nil {
		return nil, errEpisodeCommentsUnavailable
	}
	return &p, nil
}

// episodeCommentsPage is a page of the app comment list, as far as it is
// read. The total and the continuation cursor live in common_list_info;
// the cursor is a JSON string ({"session_id":...,"offset":N}) sent back
// verbatim for the next page.
type episodeCommentsPage struct {
	Code json.RawMessage `json:"code"`
	Data *struct {
		DataList []struct {
			Comment *struct {
				CommentID flexString `json:"comment_id"`
				Common    struct {
					GroupID         flexString `json:"group_id"`
					Status          flexString `json:"status"`
					CreateTimestamp flexInt    `json:"create_timestamp"`
					Content         struct {
						Text string `json:"text"`
					} `json:"content"`
					UserInfo struct {
						BaseInfo struct {
							UserName   string `json:"user_name"`
							UserAvatar string `json:"user_avatar"`
						} `json:"base_info"`
					} `json:"user_info"`
				} `json:"common"`
				Stat struct {
					DiggCount flexInt `json:"digg_count"`
				} `json:"stat"`
			} `json:"comment"`
		} `json:"data_list"`
		ListInfo struct {
			Total      flexInt         `json:"total"`
			TotalCount flexInt         `json:"total_count"`
			HasMore    json.RawMessage `json:"has_more"`
			Cursor     flexString      `json:"cursor"`
		} `json:"common_list_info"`
	} `json:"data"`
}

type episodeCommentItem struct {
	id     string
	review Review
}

// parseEpisodeComments maps a page onto Reviews: author and avatar from
// user_info.base_info, the text as written (sticker codes like [爱慕]
// stay as they are), time from create_timestamp, likes from
// stat.digg_count, no rating. Rows of another episode, or not shown
// (status other than 1), are skipped.
func parseEpisodeComments(p *episodeCommentsPage, vid string) (items []episodeCommentItem, total int, next string, hasMore bool) {
	if p.Data == nil {
		return nil, 0, "", false
	}
	info := p.Data.ListInfo
	total = max(int(info.Total), int(info.TotalCount))
	next = strings.TrimSpace(string(info.Cursor))
	if raw := strings.TrimSpace(string(info.HasMore)); raw != "" && raw != "null" {
		switch strings.ToLower(strings.Trim(raw, `"`)) {
		case "true", "1", "yes":
			hasMore = true
		}
	}
	for _, row := range p.Data.DataList {
		cm := row.Comment
		if cm == nil {
			continue
		}
		if g := string(cm.Common.GroupID); g != "" && g != vid {
			continue
		}
		if s := string(cm.Common.Status); s != "" && s != "1" {
			continue
		}
		content := strings.TrimSpace(cm.Common.Content.Text)
		if content == "" {
			continue
		}
		rv := Review{
			Author:  strings.TrimSpace(cm.Common.UserInfo.BaseInfo.UserName),
			Avatar:  imageURL(cm.Common.UserInfo.BaseInfo.UserAvatar),
			Content: content,
			Likes:   max(int(cm.Stat.DiggCount), 0),
		}
		if ts := int64(cm.Common.CreateTimestamp); ts > 0 {
			if ts > 1e11 { // milliseconds, should the API ever send them
				ts /= 1000
			}
			rv.Time = time.Unix(ts, 0)
		}
		items = append(items, episodeCommentItem{id: strings.TrimSpace(string(cm.CommentID)), review: rv})
	}
	return items, total, next, hasMore
}
