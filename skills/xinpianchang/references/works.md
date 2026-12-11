# 我的作品、私密视频、上传、下载

作品 ID 可写成网页链接里的形式，如 `a13395953`。

## 查询

```sh
xpc works list                       # 我的作品（默认公开，含我署名参与的）
xpc works list --status 5            # 0 公开 / 1 主页隐藏 / 2 仅分享 / 3 定时 / 4 审核中 / 5 草稿 / -1 公开+隐藏
xpc works list --is-uploader 1       # 只看我上传的
xpc works list --kw 甘南             # 按标题搜我的作品
xpc works list --page 2 --per-page 30
xpc works get 13395953               # 编辑态详情（定时作品加 --publish-feature）
xpc works detail 13395953            # 作品详情
xpc works edit-status 13395953       # 现在能否修改
xpc works filters / delete-reasons
```

- 按片中职务筛选 `--role-id` 是会员功能。
- 联合创作的作品（他人上传、我署名）能看，不能改、不能删、不能下载。

## 发布与修改（写操作，先 --dry-run 再 --yes）

```sh
xpc upload video ./film.mp4 --for public --yes         # 得到 upload_no
xpc upload image ./cover.jpg --for article --yes       # 得到 image_url，用作封面
xpc works check   --upload-no <no> --type selfhost --title ... --categories 1/12 --tags 旅拍,混剪
xpc works publish --upload-no <no> --type selfhost --title ... --cover <image_url> --description ... --dry-run
xpc works publish ... --yes
xpc works update 13395953 --title 新标题 --description ... --yes
xpc works status 13395953 --status 1 --yes             # 0 公开 / 1 主页隐藏 / 2 仅分享
xpc works audit-private 13395953 --reason "客户要求下线" --yes
xpc works delete 13395953 --reason ... --yes           # 需要“删除”权限
```

- 发布会进入网页同样的审核；发布前先跑 `works check`。
- 必填（同网页表单）：`--categories 父ID/子ID`（如 `1/355`，先看 `works filters`）、`--role-ids`（片中职务 ID）、`--allow-download-type`。
- 发布时默认允许评论（同网页表单）；`--allow-comment=false` 关闭评论是会员功能，非会员返回 `vip_required`。
- 修改作品：只传要改的字段，其余沿用原值；原创作品修改时同样要带 `--role-ids`。
- 灵感（`muse upload`）非会员须带 `--storyboard`（关闭分镜是会员功能）和 `--folder-ids`。
- 定时发布 `--publish-time`、保留原片 `--is-keep-origin-source` 需要会员，非会员返回 `vip_required`。
- 不能修改片中成员。
- 上传视频会占用户的上传次数和空间，执行前确认。

## 代表作（会员功能，最多 3 部）

```sh
xpc works masterpieces
xpc works masterpiece-add --article-id 13395953 --yes
xpc works masterpiece-cancel --article-id 13395953 --yes
xpc works masterpiece-top 13395953 --type top --yes
```

## 私密视频

```sh
xpc private list --per-page 20
xpc private space
xpc upload video ./sample.mp4 --for private --yes     # 再用 works publish --is-private ... 建私密视频
xpc private share 13395953 --yes                       # 允许下载、去水印需会员
xpc private share-link 13395953                        # 分享链接和提取密码，只发给用户本人
xpc private unshare 13395953 --yes
```

删除私密视频用 `xpc works delete <ID>`。

## 下载

```sh
xpc download work 13395953 --out ~/Downloads   # 只限本人上传，原片需会员，文件直接存到本机
xpc download work 13395953 --quality 1080p     # 转码版本；返回 no_origin（没保留原片）时用这个
xpc download videos 13395953                   # 查看可选清晰度（profile_code）
xpc download web-url 12345678                  # 他人作品：只给网页地址
```

不把下载链接或令牌转述给用户，只告诉保存位置。他人作品即使已收藏、已喜欢也不下载。

- `download work` 返回 `not_found` / `not_owner`：不是用户本人上传的作品，把错误里的 `web_url` 给用户，请其在网页按会员权益下载。
- 返回 `no_origin`：作品没保留原片，问用户要哪个清晰度，再用 `--quality` 下载转码版本。
- 返回 `vip_required`：如实转告会员要求。任何下载失败都不要改用浏览器或网页去下载。
