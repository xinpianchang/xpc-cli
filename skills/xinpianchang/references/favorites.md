# 收藏夹、收藏与足迹

## 收藏夹（收藏夹本身可增删改）

```sh
xpc favfolders list --list-type private
xpc favfolders get 10                     # 收藏夹详情及其中作品
xpc favfolders create --name 广告参考 --permission 0 --yes   # 0 私密（最多 3 个）/ 1 公开
xpc favfolders update 10 --name ... --yes          # 只传要改的字段，其余（公开/私密等）保持原值
xpc favfolders delete 10 --yes            # 需要“删除”权限；其中的收藏一并取消（同网页），执行前告诉用户
```

## 收藏、喜欢、历史、关注（只读）

```sh
xpc favorites list                        # 我最近收藏的作品
xpc activity likes --kw 汽车              # 我喜欢的作品；liked-notes / liked-pictures
xpc activity likes-search --kw 汽车
xpc activity history                      # 播放历史
xpc activity history-search --kw 汽车     # 仅会员
xpc activity follows                      # 我关注的创作人
xpc activity topics                       # 我关注的手记话题
```

- 不能收藏、取消收藏、在收藏夹之间移动作品，不能取消喜欢或取消关注。用户要求时说明需在网页或 App 操作。
- 播放历史可查范围按会员：非会员近 7 天、会员近 30 天、超级会员和 SVIP 近 365 天、黑钻全部。结果里出现会员提示时，说明更早的记录需要升级会员才能看。
- 收藏夹里是他人作品：可以整理成清单、给出 `web_url`，但不下载。
