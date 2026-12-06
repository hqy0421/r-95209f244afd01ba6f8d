# RibbonRelay

手工织带工坊的离散织稿服务。用色经、色纬和组织格写稿，编译成可连续操作的挑经动作。每道纬包含抬下动作、梭行方向和纬色。独立校样会按实际动作重建织纹，指出结构或颜色偏差，并标出过长的纵向浮线。改幅保留指定固定点，可直接编织新窗口。

## 启动

需要 Go 1.23 和标准库。应用默认监听本机，工作单保存在当前进程中。一次进程最多打开 64 张工作单。

```sh
go test ./...
go run ./cmd/ribbonrelay
```

## 浏览器工作台

在服务地址的根路径打开工坊。载入示例花稿后可以生成挑线并校样，点击织纹查看经纬坐标、露出的纱线，再打开真实工作单按批确认。改幅台比较两幅校样及保留、加经和裁去区间，接受尺寸后才改写编辑器。花稿册按经手人或标签查找修订，历史版本可送回编辑器；启动参数加 `-catalog data/catalog.json` 时花稿册跨进程保留，实织工作单仍和当前进程绑定。

备纱试算按绝对经纬窗口取色，估算织缩、废料、纬尾和洗后尺寸。线密度与购买价格只计入已知规格的用色，估算表可下载 CSV。色面统计基于真实重放，可以限定一段绝对坐标查看露经和露纬比例及交错频次。两项均从织稿台当前编辑内容读取。

## 试织

在另一终端执行以下命令。新进程的首张工作单是 `band-1`。

```sh
base=http://127.0.0.1:8080/v1
curl -fsS -H 'Content-Type: application/json' --data-binary @examples/band.json "$base/compile"
curl -fsS -H 'Content-Type: application/json' --data-binary @examples/band.json "$base/orders"
curl -fsS -H 'Content-Type: application/json' -d '{"cursor":0,"count":2}' "$base/orders/band-1/advance"
curl -fsS -H 'Content-Type: application/json' -d '{"cursor":2,"count":2}' "$base/orders/band-1/advance"
curl -fsS "$base/orders/band-1/transcript?offset=0&limit=4"
curl -fsS -H 'Content-Type: application/json' --data-binary @examples/resize.json "$base/resize"
```

样例经线从绝对经号 −1 到 3。第一道纬从右到左，抬起 0 和 1 号经，正面依次看到 sand、indigo、linen、sand、sand。第二道沿用抬起的经线，从相反方向投梭。织到两道时可以看到从第 0 纬开始尚未闭合的浮线。下一批第 2 纬换组织，这些跨批浮线随换面而闭合。右侧固定改为三根经时，新窗口保留经号 1 到 3，左侧裁去 −1 和 0 号经，第一道正面变为 linen、sand、sand。

## HTTP 合同

| 方法及路径 | 输入 | 结果 |
|---|---|---|
| GET /healthz | 无 | 进程状态 |
| POST /v1/compile | Job | 可独立重放的 Plan |
| POST /v1/inspect | target 为 Job，observed 为 Plan | 实际色面、格点差异和浮线 |
| POST /v1/resize | job 为 Job，width 为目标经数，anchor 为 left、center 或 right | 幅面变化、改幅计划与校样 |
| POST /v1/orders | Job | 新工作单和初始位置 |
| GET /v1/orders/{id} | 无 | 当前工作边界及未闭合浮线 |
| POST /v1/orders/{id}/advance | cursor 为已确认道数，count 为本次数量 | 挑线批次、校样与提交后位置 |
| GET /v1/orders/{id}/transcript | offset、limit，默认 0 和 64 | 已确认步骤的分页记录 |

应用以 HTTP 400 表示请求 JSON 不符合格式，413 表示超过 4 MiB，422 表示织稿、指令或区间不可用，409 表示过期游标，404 表示工作单不存在，503 表示工作室已满。过期提交和超范围批次均保留已确认位置。单批和单页上限为 64 道。

## 织稿和校样约定

- 经和纬均采用零基绝对坐标，支持负坐标。周期以绝对坐标 0 为相位原点。读取负坐标时回绕到相应循环末尾。窗口支持 1–256 根经和 1–512 道纬。
- `chart.warp` 和 `chart.weft` 各是 1–32 个循环色名，每个非空色名最多 48 字节。矩形 `chart.rows` 最多 32×32，U 表示经在纬上方，D 表示经在纬下方。相同色名也可以有不同交错结构。
- 计划头记录第一道纬前的梭位、经色和窗口，所有经初始处于下位。每步的 `raise` 和 `lower` 为递增的绝对经号。梭子每道从其所在一端到另一端，投梭和打纬构成一道完整操作。
- 校样要求实织计划覆盖相同窗口，并按实际记录用料和起梭。任何格的上下关系或正面颜色不合都会返回该格的目标及实况。一根经在连续多道处于同一面便构成纵向浮线，超过 `float_limit` 才报告。试织批次只结算已闭合浮线，进行中的过长浮线放在工作单状态。全稿结束时结算其余浮线。浮线提示用于复核，可以继续试织。
- 改幅以含端点的绝对经号返回重叠、裁去和新增范围。偶数宽度取中间偏左的经作中心固定点。横幅的共同周期采用各经完整 U/D 组织列和经色的重复周期，`visible` 是当前可见列签名序列在有限窗口中的最小重复间距，可包含末尾残段。完整循环数及余经数按共同周期计算。
