# 手记、灵感、作品专辑

## 手记

```sh
xpc notes list
xpc notes get 123
xpc upload image ./a.jpg --for note --yes            # 得到 image_url
xpc notes check   --title 探班 --content ... --images url1,url2
xpc notes publish --title 探班 --content ... --images url1,url2 --dry-run
xpc notes publish ... --yes
xpc notes update 123 --title ... --content ... --yes
xpc notes delete 123 --yes                           # 需要“删除”权限
```

图片和视频二选一，图片最多 20 张；视频先 `xpc upload video ... --for note`。发布走网页同样的审核和敏感词。

## 灵感

```sh
xpc muse folders
xpc muse list
xpc muse upload --upload-no <no> --type selfhost --title ... --cover <image_url> --categories 1/355 --tags 测试 \
  --allow-download-type only_self --folder-ids 1,2 --storyboard --yes   # 非会员必须带 --storyboard
```

灵感等同于发一部“非原创”作品，必须放进至少一个灵感文件夹。删除灵感用 `xpc works delete`。

## 作品专辑

```sh
xpc albums list
xpc albums get 20
xpc albums works 20
xpc albums create --title 汽车广告 --description ... --yes      # 标题 ≤16 字
xpc albums update 20 --title ... --yes
xpc albums add-works 20 --article-ids 101,102 --yes              # 只能加我自己的作品
xpc albums remove-work 20 101 --yes
xpc albums delete 20 --yes                                       # 需要“删除”权限
```

注意：`add-works` 默认会把作品在个人主页隐藏（网页同样行为）；想保留在主页显示，加 `--hide-in-space=false`，并提前告诉用户。
