package model

import "time"

type Category struct {
	ID          uint64 `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	SortOrder   int    `json:"sort_order"`
	Count       int    `json:"count,omitempty"`
}

type Tag struct {
	ID    uint64 `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"count,omitempty"`
}

type Attachment struct {
	ID           uint64    `json:"id"`
	TutorialID   uint64    `json:"tutorial_id,omitempty"`
	TutorialName string    `json:"tutorial_name,omitempty"`
	OriginalName string    `json:"name"`
	MimeType     string    `json:"mime_type"`
	SizeBytes    int64     `json:"size_bytes"`
	Downloads    uint64    `json:"downloads"`
	CreatedAt    time.Time `json:"created_at"`
}

type TutorialSummary struct {
	ID            uint64     `json:"id"`
	Title         string     `json:"title"`
	Summary       string     `json:"summary"`
	Category      Category   `json:"category"`
	Tags          []Tag      `json:"tags"`
	CoverURL      string     `json:"cover_url"`
	ReadTime      int        `json:"read_time"`
	Views         uint64     `json:"views"`
	Likes         uint64     `json:"likes"`
	CommentsCount uint64     `json:"comments_count"`
	Featured      bool       `json:"featured"`
	Status        uint8      `json:"status,omitempty"`
	AuthorName    string     `json:"author_name,omitempty"`
	PublishedAt   *time.Time `json:"published_at,omitempty"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type TutorialDetail struct {
	TutorialSummary
	ContentHTML string       `json:"content_html,omitempty"`
	TocDepth    uint8        `json:"toc_depth"`
	TocItems    []TocItem    `json:"toc_items"`
	Liked       bool         `json:"liked"`
	Attachments []Attachment `json:"attachments"`
}

// TocItem 是作者为一篇文章里的某个标题指定的目录层级。
// Index 是该标题在正文全部 h2/h3/h4 中按文档顺序的序号（从 0 开始）；
// Level 取值：0=不进目录，1=父级，2=子级。
//
// 只要一篇文章存在任意一条 TocItem，就说明作者已经显式保存过目录设置，
// 读取时不再按标签自动推断——这样作者把某一项设成「不进目录」也能生效。
type TocItem struct {
	Index int   `json:"index"`
	Level uint8 `json:"level"`
}

type TutorialInput struct {
	Title       string    `json:"title"`
	Summary     string    `json:"summary"`
	ContentHTML string    `json:"content_html"`
	CategoryID  uint64    `json:"category_id"`
	TagIDs      []uint64  `json:"tag_ids"`
	CoverURL    string    `json:"cover_url"`
	Status      uint8     `json:"status"`
	Featured    bool      `json:"featured"`
	TocDepth    uint8     `json:"toc_depth"`
	TocItems    []TocItem `json:"toc_items"`
}

type Comment struct {
	ID          uint64     `json:"id"`
	TutorialID  uint64     `json:"tutorial_id"`
	Tutorial    string     `json:"tutorial,omitempty"`
	ParentID    *uint64    `json:"parent_id,omitempty"`
	Name        string     `json:"name"`
	AvatarURL   string     `json:"avatar_url"`
	Content     string     `json:"content"`
	Status      uint8      `json:"status"`
	IsAdmin     bool       `json:"is_admin"`
	CreatedAt   time.Time  `json:"created_at"`
	PublishedAt *time.Time `json:"published_at,omitempty"`
}

type CommentInput struct {
	Content  string  `json:"content"`
	Nickname string  `json:"nickname"`
	QQ       string  `json:"qq"`
	ParentID *uint64 `json:"parent_id"`
	Website  string  `json:"website"`
}

type SiteStats struct {
	Tutorials  int    `json:"tutorials"`
	Views      uint64 `json:"views"`
	Likes      uint64 `json:"likes"`
	Categories int    `json:"categories"`
}

type DayViews struct {
	Date  string `json:"date"`
	Views uint64 `json:"views"`
}

type AdminStats struct {
	Published  int               `json:"published"`
	Drafts     int               `json:"drafts"`
	Views      uint64            `json:"views"`
	Likes      uint64            `json:"likes"`
	Pending    int               `json:"pending_comments"`
	DailyViews []DayViews        `json:"daily_views"`
	Recent     []TutorialSummary `json:"recent"`
}
