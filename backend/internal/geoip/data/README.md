# 离线归属地库

本目录只内嵌 ip2region v2 的 IPv4 / IPv6 xdb（gzip 压缩），程序首次查询时才解压，
不访问外部网络，也不包含 GeoLite2 数据。

| 文件 | 来源 | 许可证 | 说明 |
|---|---|---|---|
| `ip2region_v4.xdb.gz` | https://github.com/lionsoul2014/ip2region | Apache-2.0 | IPv4 城市级 / 运营商 |
| `ip2region_v6.xdb.gz` | https://github.com/lionsoul2014/ip2region | Apache-2.0 | IPv6 城市级 / 运营商 |
| `LICENSE-ip2region.md` | 同上 | Apache-2.0 | ip2region 许可证与署名 |

`internal/geoip` 用 ip2region 解析离线归属地。数据取自上游仓库，版本与压缩前校验值
以本说明的记录为准；本仓库不包含 MaxMind GeoLite2 数据。

## 更新方式

```bash
curl -fsSL -o ip2region_v4.xdb https://raw.githubusercontent.com/lionsoul2014/ip2region/master/data/ip2region_v4.xdb
curl -fsSL -o ip2region_v6.xdb https://raw.githubusercontent.com/lionsoul2014/ip2region/master/data/ip2region_v6.xdb
gzip -9 -n -c ip2region_v4.xdb > internal/geoip/data/ip2region_v4.xdb.gz
gzip -9 -n -c ip2region_v6.xdb > internal/geoip/data/ip2region_v6.xdb.gz
```
