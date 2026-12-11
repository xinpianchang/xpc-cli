package commands

// 命令表：每条命令对应服务端网关的一个路由（/v2/cli/v1 下）。客户端只负责参数、确认、幂等键、上传和下载，
// 业务规则一律由服务端复用的网页接口判断。

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/xinpianchang/xpc-cli/internal/client"
)

// Param 是一个命令参数。
type Param struct {
	Name    string
	Kind    string // str,int,uint,bool,float,array,object
	Usage   string
	Query   bool // true 放 query，false 放 JSON body
	Require bool
	Default string
	// SendDefault：新建（POST）时即使用户没传也按 Default 发送，和网页表单默认值一致；修改时不发送，保留原值。
	SendDefault bool
}

// Cmd 是一条 CLI 命令。
type Cmd struct {
	Group   string
	Name    string
	Short   string
	Long    string
	Method  string
	Path    string   // 网关路径，{id} 等占位
	Args    []string // 位置参数名，依次填到 Path 占位
	Params  []Param
	Maps    []ParamMap // CLI 参数名到上游字段名的映射
	Write   bool       // 需要 --yes 和幂等键
	Example string
	// 客户端特殊处理
	Kind string // "" 普通；"download" 下载本人作品；"upload" 带文件上传；"logout" 等
}

// Groups 是顶层命令组的顺序与说明。
var Groups = []struct{ Name, Short string }{
	{"auth", "登录、授权状态、设备与退出"},
	{"profile", "我的个人资料、隐私设置、获奖、合作品牌"},
	{"works", "我的作品：列表、详情、发布、修改、状态、代表作"},
	{"private", "我的私密视频：列表、分享、空间"},
	{"notes", "我的手记：列表、详情、发布、修改"},
	{"muse", "我的灵感：文件夹、列表、上传"},
	{"albums", "我的作品专辑：列表、详情、创建、增删作品"},
	{"favfolders", "我的收藏夹：列表、详情、创建、修改、删除"},
	{"favorites", "我收藏的作品（只读）"},
	{"activity", "我的足迹：喜欢、播放历史、关注（只读）"},
	{"upload", "上传：视频分片、图片"},
	{"download", "下载我自己的作品"},
	{"self", "版本"},
}

// AllCommands 是 A–J 全部命令。
var AllCommands = []Cmd{
	// profile
	{Group: "profile", Name: "get", Short: "读取我的资料", Method: "GET", Path: "/profile"},
	{Group: "profile", Name: "update", Short: "修改我的资料", Method: "PATCH", Path: "/profile", Write: true,
		Params: []Param{{Name: "nickname", Kind: "str", Usage: "昵称"}, {Name: "avatar", Kind: "str", Usage: "头像图片地址（先用 upload image 上传）"},
			{Name: "profile", Kind: "str", Usage: "简介，≤200 字"}, {Name: "gender", Kind: "int", Usage: "性别：0 保密 / 1 男 / 2 女"},
			{Name: "birthday", Kind: "int", Usage: "生日，格式 YYYYMMDD，如 19881023（不是时间戳）"}, {Name: "school", Kind: "str", Usage: "学校，≤100 字"},
			{Name: "roleCode", Kind: "str", Usage: "职业编码"},
			{Name: "locationCountry", Kind: "str", Usage: "国家编码：中国 CN，其他国家三位码如 ALB；用 xpc profile regions 查"},
			{Name: "locationProvince", Kind: "str", Usage: "省编码：中国为 6 位国标码如 130000（河北），国外如 ALB.EL"},
			{Name: "locationCity", Kind: "str", Usage: "市编码：如 130100（石家庄）"}, {Name: "locationArea", Kind: "str", Usage: "区县编码（可选）"},
			{Name: "schoolHomepageDisplay", Kind: "str", Usage: "学校是否在主页展示：visible / invisible"}, {Name: "sexHomepageDisplay", Kind: "str", Usage: "性别是否在主页展示：visible / invisible"},
			{Name: "birthdayHomepageDisplay", Kind: "str", Usage: "生日是否在主页展示：visible / invisible"}},
		Example: "xpc profile update --nickname 场长 --profile 导演/剪辑 --yes\nxpc profile regions --kw 石家庄          # 先查地区编码\nxpc profile update --locationCountry CN --locationProvince 130000 --locationCity 130100 --yes\nxpc profile update --birthday 19881023 --yes"},
	{Group: "profile", Name: "privacy", Short: "读取我的隐私设置", Method: "GET", Path: "/profile/privacy"},
	{Group: "profile", Name: "privacy-set", Short: "修改一项隐私设置", Method: "POST", Path: "/profile/privacy", Write: true,
		Params:  []Param{{Name: "name", Kind: "str", Usage: "设置项，如 hideNotes", Require: true}, {Name: "status", Kind: "str", Usage: "on 或 off", Require: true}},
		Maps:    []ParamMap{{"name", "privacyName"}, {"status", "setStatus"}},
		Example: "xpc profile privacy-set --name hideNotes --status on --yes"},
	{Group: "profile", Name: "awards", Short: "我的获奖信息", Method: "GET", Path: "/profile/awards", Params: pageParams()},
	{Group: "profile", Name: "award-catalog", Short: "获奖配置选项", Method: "GET", Path: "/profile/awards/catalog"},
	{Group: "profile", Name: "award-add", Short: "添加获奖信息（网页要求 SVIP 或机构认证）", Method: "POST", Path: "/profile/awards", Write: true,
		Params: []Param{{Name: "title", Kind: "str", Usage: "奖项名称", Require: true}, {Name: "code", Kind: "str", Usage: "奖项 code", Require: true},
			{Name: "type", Kind: "str", Usage: "奖项类别", Require: true}, {Name: "team", Kind: "str", Usage: "获奖主体", Require: true},
			{Name: "time", Kind: "uint", Usage: "获奖时间（Unix 秒）", Require: true}, {Name: "article-id", Kind: "uint", Usage: "关联作品"},
			{Name: "evidence", Kind: "array", Usage: "证明材料"}},
		Maps:    []ParamMap{{"title", "award_title"}, {"code", "award_code"}, {"type", "award_type"}, {"team", "award_team"}, {"time", "award_time"}, {"article-id", "article_id"}, {"evidence", "award_evidence"}},
		Example: "xpc profile award-add --title 金雀奖 --code ... --type ... --team 个人 --time 1793462400 --yes"},
	{Group: "profile", Name: "award-update", Short: "修改获奖信息", Method: "POST", Path: "/profile/awards/{id}", Write: true, Args: []string{"id"},
		Params: []Param{{Name: "title", Kind: "str"}, {Name: "code", Kind: "str"}, {Name: "type", Kind: "str"}, {Name: "team", Kind: "str"},
			{Name: "time", Kind: "uint", Usage: "获奖时间（Unix 秒）"}, {Name: "article-id", Kind: "uint"}, {Name: "evidence", Kind: "array"}},
		Maps: []ParamMap{{"title", "award_title"}, {"code", "award_code"}, {"type", "award_type"}, {"team", "award_team"}, {"time", "award_time"}, {"article-id", "article_id"}, {"evidence", "award_evidence"}}},
	{Group: "profile", Name: "award-delete", Short: "删除获奖信息", Method: "DELETE", Path: "/profile/awards/{id}", Write: true, Args: []string{"id"}},
	{Group: "profile", Name: "brands", Short: "我的合作品牌", Method: "GET", Path: "/profile/brands",
		Params: []Param{{Name: "page", Kind: "int", Query: true}, {Name: "page-size", Kind: "int", Query: true}}},
	{Group: "profile", Name: "brand-add", Short: "添加合作品牌", Method: "POST", Path: "/profile/brands", Write: true,
		Params: []Param{{Name: "brand-ids", Kind: "uints", Usage: "品牌 ID 列表，逗号分隔", Require: true}},
		Maps:   []ParamMap{{"brand-ids", "brand_ids"}}},
	{Group: "profile", Name: "brand-delete", Short: "删除合作品牌", Method: "DELETE", Path: "/profile/brands", Write: true,
		Params: []Param{{Name: "brand-ids", Kind: "uints", Require: true}}, Maps: []ParamMap{{"brand-ids", "brand_ids"}}},

	// works
	{Group: "works", Name: "list", Short: "我的作品列表", Method: "GET", Path: "/works",
		Params: []Param{{Name: "status", Kind: "str", Query: true, Usage: "0 公开/1 主页隐藏/2 仅分享/3 定时/4 审核中/5 草稿/-1 公开+隐藏"},
			{Name: "type", Kind: "str", Query: true, Usage: "public / private / allPublic"}, {Name: "kw", Kind: "str", Query: true, Usage: "标题关键词"},
			{Name: "is-uploader", Kind: "int", Query: true, Usage: "1 只看我上传的；默认 0 含我署名参与的"},
			{Name: "page", Kind: "int", Query: true}, {Name: "per-page", Kind: "int", Query: true, Usage: "每页条数，最大 50"},
			{Name: "order", Kind: "str", Query: true}, {Name: "cate-id", Kind: "uint", Query: true}, {Name: "collection-id", Kind: "uint", Query: true},
			{Name: "role-id", Kind: "str", Query: true, Usage: "片中职务（会员）"}},
		Maps:    []ParamMap{{"status", "public_status"}, {"is-uploader", "is_uploader"}, {"per-page", "per_page"}, {"cate-id", "cate_id"}, {"collection-id", "collection_id"}, {"role-id", "role_id"}},
		Example: "xpc works list --status 5；xpc works list --kw 甘南"},
	{Group: "works", Name: "filters", Short: "我的作品筛选项", Method: "GET", Path: "/works/filters",
		Params: []Param{{Name: "status", Kind: "str", Query: true}}, Maps: []ParamMap{{"status", "public_status"}}},
	{Group: "works", Name: "delete-reasons", Short: "删除作品的可选原因", Method: "GET", Path: "/works/delete-reasons"},
	{Group: "works", Name: "get", Short: "我的一部作品（编辑态）", Method: "GET", Path: "/works/{id}", Args: []string{"id"},
		Params: []Param{{Name: "publish-feature", Kind: "bool", Query: true, Usage: "读取定时发布的作品用 1"}},
		Maps:   []ParamMap{{"publish-feature", "is_publish_feature"}}},
	{Group: "works", Name: "detail", Short: "作品详情", Method: "GET", Path: "/works/{id}/detail", Args: []string{"id"},
		Params: []Param{{Name: "expand", Kind: "str", Query: true}}},
	{Group: "works", Name: "edit-status", Short: "这部作品当前是否可以修改", Method: "GET", Path: "/works/{id}/edit-status", Args: []string{"id"}},
	{Group: "works", Name: "check", Short: "发布前参数校验（不创建）", Method: "POST", Path: "/works/check", Params: worksParams(), Maps: worksMaps},
	{Group: "works", Name: "publish", Short: "发布作品（先 upload video 拿 upload_no）", Method: "POST", Path: "/works", Write: true, Params: worksParams(), Maps: worksMaps,
		Example: "xpc works publish --upload-no xxx --title 甘南 --categories 1/12 --tags 旅拍,混剪 --yes"},
	{Group: "works", Name: "update", Short: "修改我上传的作品", Method: "PATCH", Path: "/works/{id}", Args: []string{"id"}, Write: true, Params: worksParams(), Maps: worksMaps},
	{Group: "works", Name: "status", Short: "改可见性 0 公开/1 主页隐藏/2 仅分享", Method: "POST", Path: "/works/{id}/status", Args: []string{"id"}, Write: true,
		Params: []Param{{Name: "status", Kind: "int", Require: true}}, Maps: []ParamMap{{"status", "public_status"}}},
	{Group: "works", Name: "audit-private", Short: "申请转为私密作品（需审核）", Method: "POST", Path: "/works/{id}/audit-private", Args: []string{"id"}, Write: true,
		Params: []Param{{Name: "reason", Kind: "str", Require: true, Usage: "4–50 字"}}},
	{Group: "works", Name: "delete", Short: "删除我上传的作品", Method: "POST", Path: "/works/{id}/delete", Args: []string{"id"}, Write: true,
		Params: []Param{{Name: "reason", Kind: "str"}, {Name: "question", Kind: "bool"}}, Maps: []ParamMap{{"question", "questioninfo"}}},
	{Group: "works", Name: "masterpieces", Short: "我的代表作（会员）", Method: "GET", Path: "/masterpieces"},
	{Group: "works", Name: "masterpiece-count", Short: "代表作数量", Method: "GET", Path: "/masterpieces/count"},
	{Group: "works", Name: "masterpiece-add", Short: "添加代表作（会员，最多 3 部）", Method: "POST", Path: "/masterpieces", Write: true,
		Params: []Param{{Name: "article-id", Kind: "uint", Require: true}}, Maps: []ParamMap{{"article-id", "article_id"}}},
	{Group: "works", Name: "masterpiece-cancel", Short: "取消代表作", Method: "POST", Path: "/masterpieces/cancel", Write: true,
		Params: []Param{{Name: "article-id", Kind: "uint", Require: true}}, Maps: []ParamMap{{"article-id", "article_id"}}},
	{Group: "works", Name: "masterpiece-top", Short: "代表作置顶/取消置顶", Method: "POST", Path: "/masterpieces/{id}/top", Args: []string{"id"}, Write: true,
		Params: []Param{{Name: "type", Kind: "str", Require: true, Usage: "top 或 cancel"}}},

	// private
	{Group: "private", Name: "list", Short: "我的私密视频", Method: "GET", Path: "/private-videos",
		Params: []Param{{Name: "order", Kind: "str", Query: true}, {Name: "page", Kind: "int", Query: true}, {Name: "per-page", Kind: "int", Query: true, Require: true}},
		Maps:   []ParamMap{{"per-page", "per_page"}}},
	{Group: "private", Name: "space", Short: "私密视频空间用量", Method: "GET", Path: "/private-videos/space"},
	{Group: "private", Name: "share", Short: "开启私密视频分享", Method: "POST", Path: "/private-videos/{id}/share", Args: []string{"id"}, Write: true,
		Params: []Param{{Name: "allow-download", Kind: "bool", Usage: "是否允许下载（会员）"}, {Name: "watermark", Kind: "int", Usage: "水印类型"},
			{Name: "watermark-text", Kind: "str", Usage: "水印文字，≤10 字（会员去水印）"}, {Name: "sys-watermark", Kind: "int"}},
		Maps: []ParamMap{{"allow-download", "allow_download"}, {"watermark", "watermark_status"}, {"watermark-text", "watermark_text"}, {"sys-watermark", "sys_watermark_status"}}},
	{Group: "private", Name: "unshare", Short: "关闭私密视频分享", Method: "POST", Path: "/private-videos/{id}/unshare", Args: []string{"id"}, Write: true},
	{Group: "private", Name: "share-link", Short: "私密视频分享链接和密码", Method: "GET", Path: "/private-videos/{id}/share-link", Args: []string{"id"}},

	// notes
	{Group: "notes", Name: "list", Short: "我的手记", Method: "GET", Path: "/notes",
		Params: []Param{{Name: "page", Kind: "int", Query: true}, {Name: "page-size", Kind: "int", Query: true}}},
	{Group: "notes", Name: "get", Short: "手记详情", Method: "GET", Path: "/notes/{id}", Args: []string{"id"}},
	{Group: "notes", Name: "check", Short: "发布前参数校验", Method: "POST", Path: "/notes/check", Params: noteParams(), Maps: noteMaps},
	{Group: "notes", Name: "publish", Short: "发布手记（图片或视频二选一）", Method: "POST", Path: "/notes", Write: true, Params: noteParams(), Maps: noteMaps,
		Example: "xpc notes publish --title 探班 --content 文本 --images url1,url2 --yes"},
	{Group: "notes", Name: "update", Short: "修改我的手记", Method: "POST", Path: "/notes/{id}", Args: []string{"id"}, Write: true, Params: noteParams(), Maps: noteMaps},
	{Group: "notes", Name: "delete", Short: "删除我的手记", Method: "DELETE", Path: "/notes/{id}", Args: []string{"id"}, Write: true},

	// muse
	{Group: "muse", Name: "folders", Short: "我的灵感文件夹", Method: "GET", Path: "/muse/folders",
		Params: []Param{{Name: "article-id", Kind: "uint", Query: true}}, Maps: []ParamMap{{"article-id", "article_id"}}},
	{Group: "muse", Name: "list", Short: "我的灵感", Method: "GET", Path: "/muse",
		Params: []Param{{Name: "page", Kind: "int", Query: true}, {Name: "page-size", Kind: "int", Query: true}, {Name: "type", Kind: "str", Query: true}}},
	{Group: "muse", Name: "upload", Short: "上传灵感（需要文件夹）", Method: "POST", Path: "/muse", Write: true, Params: append(worksParams(),
		Param{Name: "folder-ids", Kind: "uints", Require: true, Usage: "[必填] 灵感文件夹 ID，逗号分隔"}), Maps: append([]ParamMap{{"folder-ids", "muse_article_add_folder_ids"}}, worksMaps...)},

	// albums
	{Group: "albums", Name: "list", Short: "我的作品专辑", Method: "GET", Path: "/albums",
		Params: []Param{{Name: "order", Kind: "str", Query: true}, {Name: "page", Kind: "int", Query: true}, {Name: "per-page", Kind: "int", Query: true}, {Name: "article-id", Kind: "uint", Query: true}},
		Maps:   []ParamMap{{"per-page", "per_page"}, {"article-id", "article_id"}}},
	{Group: "albums", Name: "get", Short: "专辑详情", Method: "GET", Path: "/albums/{id}", Args: []string{"id"}, Params: []Param{{Name: "expand", Kind: "str", Query: true}}},
	{Group: "albums", Name: "works", Short: "专辑里的作品", Method: "GET", Path: "/albums/{id}/works", Args: []string{"id"},
		Params: []Param{{Name: "order", Kind: "str", Query: true}, {Name: "page", Kind: "int", Query: true}, {Name: "per-page", Kind: "int", Query: true}, {Name: "kw", Kind: "str", Query: true}},
		Maps:   []ParamMap{{"per-page", "per_page"}}},
	{Group: "albums", Name: "create", Short: "创建专辑", Method: "POST", Path: "/albums", Write: true,
		Params: []Param{{Name: "title", Kind: "str", Require: true, Usage: "≤16 字"}, {Name: "description", Kind: "str", Usage: "≤100 字"}, {Name: "cover", Kind: "str"}}},
	{Group: "albums", Name: "update", Short: "修改我的专辑", Method: "POST", Path: "/albums/{id}", Args: []string{"id"}, Write: true,
		Params: []Param{{Name: "title", Kind: "str", Require: true}, {Name: "description", Kind: "str"}, {Name: "cover", Kind: "str"}}},
	{Group: "albums", Name: "delete", Short: "删除我的专辑", Method: "DELETE", Path: "/albums/{id}", Args: []string{"id"}, Write: true},
	{Group: "albums", Name: "add-works", Short: "把我自己的作品加入专辑", Method: "POST", Path: "/albums/{id}/works", Args: []string{"id"}, Write: true,
		Params: []Param{{Name: "article-ids", Kind: "array", Require: true, Usage: "作品 ID，逗号分隔"}, {Name: "hide-in-space", Kind: "bool", Usage: "是否在个人主页隐藏"}},
		Maps:   []ParamMap{{"article-ids", "article_ids"}, {"hide-in-space", "is_hide_in_space"}}},
	{Group: "albums", Name: "remove-work", Short: "把作品移出专辑", Method: "DELETE", Path: "/albums/{cid}/works/{id}", Args: []string{"cid", "id"}, Write: true},

	// favfolders
	{Group: "favfolders", Name: "list", Short: "我的收藏夹", Method: "GET", Path: "/favfolders",
		Params: []Param{{Name: "kw", Kind: "str", Query: true}, {Name: "page", Kind: "int", Query: true}, {Name: "size", Kind: "int", Query: true},
			{Name: "list-type", Kind: "str", Query: true, Usage: "public / private"}, {Name: "sort", Kind: "str", Query: true}},
		Maps: []ParamMap{{"list-type", "list_type"}}},
	{Group: "favfolders", Name: "get", Short: "收藏夹详情及其中作品", Method: "GET", Path: "/favfolders/{id}", Args: []string{"id"},
		Params: []Param{{Name: "page", Kind: "int", Query: true}, {Name: "size", Kind: "int", Query: true}, {Name: "kw", Kind: "str", Query: true}, {Name: "sort", Kind: "str", Query: true}}},
	{Group: "favfolders", Name: "create", Short: "创建收藏夹（私密最多 3 个）", Method: "POST", Path: "/favfolders", Write: true,
		Params: []Param{{Name: "name", Kind: "str", Require: true}, {Name: "permission", Kind: "int", Usage: "0 私密 / 1 公开"}, {Name: "desc", Kind: "str"},
			{Name: "cover-desc", Kind: "str"}, {Name: "icon-url", Kind: "str"}},
		Maps: []ParamMap{{"desc", "desc_detail"}, {"cover-desc", "cover_desc"}, {"icon-url", "icon_url"}}},
	{Group: "favfolders", Name: "update", Short: "修改我的收藏夹", Method: "POST", Path: "/favfolders/{id}", Args: []string{"id"}, Write: true,
		Params: []Param{{Name: "name", Kind: "str"}, {Name: "permission", Kind: "int"}, {Name: "desc", Kind: "str"}, {Name: "cover-desc", Kind: "str"}, {Name: "icon-url", Kind: "str"}},
		Maps:   []ParamMap{{"desc", "desc_detail"}, {"cover-desc", "cover_desc"}, {"icon-url", "icon_url"}}},
	{Group: "favfolders", Name: "delete", Short: "删除我的收藏夹", Method: "DELETE", Path: "/favfolders/{id}", Args: []string{"id"}, Write: true},

	// favorites / activity（只读）
	{Group: "favorites", Name: "list", Short: "我最近收藏的作品（只读）", Method: "GET", Path: "/favorites",
		Params: []Param{{Name: "page", Kind: "int", Query: true}, {Name: "page-size", Kind: "int", Query: true}}},
	{Group: "activity", Name: "likes", Short: "我喜欢过的作品（只读）", Method: "GET", Path: "/likes",
		Params: []Param{{Name: "kw", Kind: "str", Query: true}, {Name: "max-id", Kind: "str", Query: true}, {Name: "size", Kind: "int", Query: true}},
		Maps:   []ParamMap{{"max-id", "max_id"}}},
	{Group: "activity", Name: "liked-notes", Short: "我喜欢过的手记（只读）", Method: "GET", Path: "/likes/notes",
		Params: []Param{{Name: "size", Kind: "int", Query: true}, {Name: "max-id", Kind: "str", Query: true}}, Maps: []ParamMap{{"max-id", "max_id"}}},
	{Group: "activity", Name: "liked-pictures", Short: "我喜欢过的图片（只读）", Method: "GET", Path: "/likes/pictures",
		Params: []Param{{Name: "size", Kind: "int", Query: true}, {Name: "max-id", Kind: "str", Query: true}}, Maps: []ParamMap{{"max-id", "max_id"}}},
	{Group: "activity", Name: "likes-search", Short: "搜索我喜欢过的作品（只读）", Method: "GET", Path: "/likes/search",
		Params: []Param{{Name: "kw", Kind: "str", Query: true, Require: true}, {Name: "page", Kind: "int", Query: true}, {Name: "page-size", Kind: "int", Query: true}}},
	{Group: "activity", Name: "history", Short: "我的播放历史（可查范围按会员）", Method: "GET", Path: "/history",
		Params: []Param{{Name: "list-type", Kind: "str", Query: true, Usage: "week/month/year/all"}, {Name: "page", Kind: "int", Query: true},
			{Name: "page-size", Kind: "int", Query: true}, {Name: "page-token", Kind: "str", Query: true}},
		Maps: []ParamMap{{"list-type", "list_type"}, {"page-token", "page_token"}}},
	{Group: "activity", Name: "history-search", Short: "搜索我的播放历史（仅会员）", Method: "GET", Path: "/history/search",
		Params: []Param{{Name: "kw", Kind: "str", Query: true, Require: true}, {Name: "page", Kind: "int", Query: true}, {Name: "page-size", Kind: "int", Query: true}}},
	{Group: "activity", Name: "follows", Short: "我关注的创作人（只读）", Method: "GET", Path: "/follows",
		Params: []Param{{Name: "page", Kind: "int", Query: true}, {Name: "page-size", Kind: "int", Query: true}, {Name: "kw", Kind: "str", Query: true}}},
	{Group: "activity", Name: "topics", Short: "我关注的手记话题（只读）", Method: "GET", Path: "/follows/topics",
		Params: []Param{{Name: "page", Kind: "int", Query: true}, {Name: "page-size", Kind: "int", Query: true}}},

	// download（只限本人作品）
	{Group: "download", Name: "work", Short: "下载我自己的作品（默认原片；--quality 下载转码版本）", Method: "GET", Path: "/downloads/works/{id}", Args: []string{"id"}, Kind: "download",
		Params: []Param{{Name: "out", Kind: "str", Usage: "保存路径；默认当前目录"},
			{Name: "quality", Kind: "str", Usage: "转码清晰度，如 1080p / 720p（xpc download videos 查看）；不填下载原片"}},
		Example: "xpc download work 13395953 --out ~/Downloads\nxpc download work 13395953 --quality 1080p --out ~/Downloads   # 没保留原片时下载转码版本"},
	{Group: "download", Name: "videos", Short: "我的作品的转码版本下载列表", Method: "GET", Path: "/downloads/works/{id}/videos", Args: []string{"id"}},
}

// ParamMap 把 CLI 参数名映射到上游字段名。
type ParamMap struct{ From, To string }

func (c Cmd) fieldName(name string) string {
	for _, m := range c.Maps {
		if m.From == name {
			return m.To
		}
	}
	return strings.ReplaceAll(name, "-", "_")
}

func pageParams() []Param {
	return []Param{{Name: "page", Kind: "int", Query: true}, {Name: "page-size", Kind: "int", Query: true}}
}

func worksParams() []Param {
	return []Param{
		{Name: "title", Kind: "str", Usage: "标题，≤40 字"}, {Name: "upload-no", Kind: "str", Usage: "上传视频后拿到的 uploadNo"},
		{Name: "type", Kind: "str", Usage: "selfhost 或 external"}, {Name: "link", Kind: "str", Usage: "外链地址"},
		{Name: "cover", Kind: "str", Usage: "封面图地址"}, {Name: "categories", Kind: "categories", Usage: "分类：父ID/子ID，多个用逗号，如 1/12"},
		{Name: "tags", Kind: "array", Usage: "标签，逗号分隔，最多 10 个"}, {Name: "description", Kind: "str", Usage: "简介，≤5000 字"},
		{Name: "is-private", Kind: "bool", Usage: "是否私密视频"}, {Name: "publish-status", Kind: "int", Usage: "可见性 0/1/2"},
		{Name: "publish-time", Kind: "int", Usage: "定时发布时间（秒）"}, {Name: "allow-comment", Kind: "bool", Default: "true", SendDefault: true, Usage: "允许评论（默认允许，同网页；关闭评论是会员功能，用 --allow-comment=false）"},
		{Name: "danmaku", Kind: "bool"}, {Name: "is-reproduce", Kind: "bool"}, {Name: "allow-download-type", Kind: "str", Usage: "only_self/only_team/all"},
		{Name: "allow-download-flags", Kind: "object", Usage: "{\"team\":true,\"vip\":true}"}, {Name: "reward-amounts", Kind: "uints"},
		{Name: "role-ids", Kind: "uints", Usage: "片中职务 ID，最多 5 个"}, {Name: "authorized-type", Kind: "int"},
		{Name: "is-original", Kind: "bool", Usage: "false 表示灵感"}, {Name: "is-keep-origin-source", Kind: "bool", Usage: "保留原片（会员）"},
		{Name: "allow-vmovier-recommend", Kind: "bool"}, {Name: "quality", Kind: "int"}, {Name: "stills", Kind: "json", Usage: "剧照 JSON：[{\"image_url\":\"...\",\"desc\":\"...\"}]"},
		{Name: "collection-ids", Kind: "uints", Usage: "加入的专辑 ID"}, {Name: "muse-folder-ids", Kind: "uints", Usage: "加入的灵感文件夹 ID"},
		{Name: "location-tag", Kind: "str"}, {Name: "award", Kind: "str"}, {Name: "external-urls", Kind: "array"},
		{Name: "is-use-shotlab", Kind: "bool"}, {Name: "used-xpc-material", Kind: "bool"}, {Name: "draft-id", Kind: "uint"},
		{Name: "storyboard", Kind: "bool", Usage: "开启分镜脚本（灵感默认开启，关闭需会员）"},
	}
}

func noteParams() []Param {
	return []Param{{Name: "title", Kind: "str", Require: true}, {Name: "content", Kind: "str"},
		{Name: "images", Kind: "array", Usage: "图片地址，逗号分隔，最多 20 张"}, {Name: "video-upload-no", Kind: "str"},
		{Name: "video-cover", Kind: "str"}, {Name: "article-id", Kind: "uint"}, {Name: "folder-id", Kind: "uint"}}
}

// worksMaps / noteMaps：CLI 参数名到网页接口字段名。
var worksMaps = []ParamMap{{"publish-status", "public_status"}, {"collection-ids", "collection_id_list"}, {"muse-folder-ids", "muse_article_add_folder_ids"}, {"storyboard", "is_storyboard_enable"}}
var noteMaps = []ParamMap{{"images", "image_list"}, {"video-upload-no", "upload_no"}}

// buildCommand 把 Cmd 变成 cobra 命令。
func (a *App) buildCommand(c Cmd) *cobra.Command {
	cmd := &cobra.Command{Use: c.Name + argsUse(c), Short: c.Short, Long: c.Long, Args: cobra.ArbitraryArgs,
		DisableFlagsInUseLine: true, Example: c.Example}
	values := map[string]*string{}
	for _, p := range c.Params {
		dv := p.Default
		values[p.Name] = &dv
		usage := p.Usage
		if p.Require {
			usage = "[必填] " + usage
		}
		switch p.Kind {
		case "bool":
			cmd.Flags().Bool(p.Name, dv == "true", usage)
		case "int", "uint":
			cmd.Flags().Int64(p.Name, 0, usage)
		default:
			cmd.Flags().String(p.Name, dv, usage)
		}
	}
	var yes, dryRun bool
	var idem string
	if c.Write {
		cmd.Flags().BoolVar(&yes, "yes", false, "确认执行（写操作必须；Skill 会先展示 --dry-run 预览给用户）")
		cmd.Flags().StringVar(&idem, "idempotency-key", "", "幂等键；不传则自动生成，重试时沿用同一键")
	}
	cmd.Flags().BoolVar(&dryRun, "dry-run", false, "只预览将发送的请求，不执行")
	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		return a.runCmd(cmd, c, values, args, yes, dryRun, idem)
	}
	return cmd
}

func argsUse(c Cmd) string {
	if len(c.Args) == 0 {
		return ""
	}
	parts := make([]string, 0, len(c.Args))
	for _, a := range c.Args {
		parts = append(parts, "<"+a+">")
	}
	return " " + strings.Join(parts, " ")
}

// runCmd 把参数转成网关请求。
func (a *App) runCmd(cmd *cobra.Command, c Cmd, values map[string]*string, args []string, yes, dryRun bool, idem string) error {
	if len(args) != len(c.Args) {
		return client.Failure("invalid_argument", cmd.CommandPath()+" 需要 "+strings.Join(c.Args, " ")+" 参数", client.ExitUsage)
	}
	path := c.Path
	for i, name := range c.Args {
		v := strings.TrimSpace(args[i])
		if name == "id" || name == "cid" {
			// 作品链接可以写 a13395953，这里只去掉 a 前缀；其余必须是数字。
			num := strings.TrimPrefix(v, "a")
			if _, err := strconv.ParseUint(num, 10, 64); err != nil {
				return client.Failure("invalid_argument", name+" 必须是数字（作品链接可写 a13395953）", client.ExitUsage)
			}
			v = num
		}
		path = strings.ReplaceAll(path, "{"+name+"}", url.PathEscape(v))
	}
	query := url.Values{}
	body := map[string]interface{}{}
	for _, p := range c.Params {
		f := cmd.Flags().Lookup(p.Name)
		if f == nil {
			continue
		}
		if !f.Changed {
			if p.SendDefault && p.Default != "" && c.Method == "POST" && p.Kind == "bool" && !p.Query {
				body[c.fieldName(p.Name)] = p.Default == "true"
			}
			continue
		}
		raw := f.Value.String()
		if p.Kind == "uints" {
			// 上游是 []uint64：逗号分隔的数字
			items := splitList(raw)
			nums := make([]uint64, 0, len(items))
			for _, it := range items {
				n, err := strconv.ParseUint(strings.TrimPrefix(it, "a"), 10, 64)
				if err != nil {
					return client.Failure("invalid_argument", "--"+p.Name+" 需要逗号分隔的数字 ID", client.ExitUsage)
				}
				nums = append(nums, n)
			}
			body[c.fieldName(p.Name)] = nums
			continue
		}
		if p.Kind == "categories" {
			// 网页格式：[{parent_id, child_id}]；命令行写 1/12,1/13
			items := splitList(raw)
			cats := make([]map[string]uint64, 0, len(items))
			for _, it := range items {
				pc := strings.SplitN(it, "/", 2)
				parent, err1 := strconv.ParseUint(strings.TrimSpace(pc[0]), 10, 64)
				var child uint64
				var err2 error
				if len(pc) == 2 {
					child, err2 = strconv.ParseUint(strings.TrimSpace(pc[1]), 10, 64)
				}
				if err1 != nil || err2 != nil {
					return client.Failure("invalid_argument", "--"+p.Name+" 格式为 父分类ID/子分类ID，多个用逗号分隔，如 1/12", client.ExitUsage)
				}
				cats = append(cats, map[string]uint64{"parent_id": parent, "child_id": child})
			}
			body[c.fieldName(p.Name)] = cats
			continue
		}
		if p.Kind == "json" {
			var v interface{}
			if err := jsonUnmarshal(raw, &v); err != nil {
				return client.Failure("invalid_argument", "--"+p.Name+" 需要 JSON", client.ExitUsage)
			}
			body[c.fieldName(p.Name)] = v
			continue
		}
		if p.Kind == "array" {
			items := splitList(raw)
			if p.Query {
				for _, it := range items {
					query.Add(c.fieldName(p.Name), it)
				}
				continue
			}
			body[c.fieldName(p.Name)] = items
			continue
		}
		if p.Kind == "object" {
			var obj map[string]interface{}
			if err := jsonUnmarshal(raw, &obj); err != nil {
				return client.Failure("invalid_argument", "--"+p.Name+" 需要 JSON 对象", client.ExitUsage)
			}
			body[c.fieldName(p.Name)] = obj
			continue
		}
		if p.Query {
			query.Set(c.fieldName(p.Name), raw)
			continue
		}
		switch p.Kind {
		case "int", "uint":
			n, err := parseInt(raw)
			if err != nil {
				return client.Failure("invalid_argument", "--"+p.Name+" 需要整数", client.ExitUsage)
			}
			body[c.fieldName(p.Name)] = n
		case "bool":
			body[c.fieldName(p.Name)] = raw == "true"
		default:
			body[c.fieldName(p.Name)] = raw
		}
	}
	for _, p := range c.Params {
		if p.Require {
			if f := cmd.Flags().Lookup(p.Name); f == nil || !f.Changed {
				return client.Failure("invalid_argument", "缺少必填参数 --"+p.Name, client.ExitUsage)
			}
		}
	}
	if c.Group == "profile" && c.Name == "update" {
		if err := validateRegionBody(body); err != nil {
			return err
		}
	}
	s, err := a.session()
	if err != nil {
		return err
	}
	if c.Write && !dryRun && !yes {
		return client.Failure("confirmation_required", "这是写操作：先用 --dry-run 预览并向用户确认，用户同意后加 --yes 执行", client.ExitUsage)
	}
	if c.Write && idem == "" {
		idem = newIdempotencyKey()
	}
	var reqBody interface{}
	if c.Method != "GET" {
		reqBody = body
	}
	req := client.Request{Method: c.Method, Path: path, Query: query, Body: reqBody, Confirm: yes, DryRun: dryRun, IdempotencyKey: idem}
	// 下载命令：CLI 自己取文件，不打印地址
	if c.Kind == "download" {
		out := ""
		if f := cmd.Flags().Lookup("out"); f != nil && f.Changed {
			out = f.Value.String()
		}
		quality := ""
		if f := cmd.Flags().Lookup("quality"); f != nil && f.Changed {
			quality = strings.TrimSpace(f.Value.String())
		}
		return a.downloadWork(cmd, s, path, out, quality)
	}
	out, err := s.Call(cmd.Context(), req)
	if err != nil {
		return err
	}
	return a.emit(out)
}

func splitList(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	parts := strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == '，' })
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
