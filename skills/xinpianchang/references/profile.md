# 个人资料、隐私、获奖、合作品牌

## 资料

```sh
xpc profile get
xpc profile update --nickname ... --profile ... --school ... --dry-run
xpc profile regions --kw 石家庄                     # 查地区编码，codes 原样传给 update
xpc profile update --locationCountry CN --locationProvince 130000 --locationCity 130100 --yes
xpc profile update --birthday 19881023 --yes       # 生日格式 YYYYMMDD，不是时间戳
xpc profile update ... --yes
xpc upload image ./me.jpg --for avatar --yes     # 得到 image_url
xpc profile update --avatar <image_url> --yes
```

地区编码：中国是 CN + 6 位国标码（省 130000、市 130100），国外是三位国家码 + 省级码（ALB / ALB.EL）。不要自己编码，先用 `profile regions` 查；编码无效或跳级时 CLI 会直接拒绝。性别 0 保密 / 1 男 / 2 女；主页展示开关 visible / invisible。

可改：头像、昵称、性别、生日、地区、学校、简介、职业，以及学校/性别/生日是否在主页展示。已认证（或认证审核中）的账号不能改昵称和职业，同网页资料页置灰，返回 `nickname_locked`，把其中的认证中心地址告诉用户。昵称、头像、简介走网页同一套敏感词审核。不能改手机号、邮箱、密码、实名。

## 隐私设置

```sh
xpc profile privacy
xpc profile privacy-set --name hideNotes --status on --yes
```

部分设置项（如隐藏个人主页访问）是会员功能。

## 获奖与合作品牌

```sh
xpc profile awards / award-catalog
xpc profile award-add --title ... --code ... --type ... --team ... --time ... --yes   # 网页要求 SVIP 或机构认证
xpc profile award-update 5 --title ... --yes
xpc profile award-delete 5 --yes                                                       # 需要“删除”权限
xpc profile brands
xpc profile brand-add --brand-ids 1,2 --yes
xpc profile brand-delete --brand-ids 1 --yes
```
