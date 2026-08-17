## Bug 是什么

同一项目已经存在某个来源时，再提交来源编号相同但内容发生变化的离线采集包，批次没有进入待裁决收件箱，而是直接显示已入账；同包中的无冲突新来源也会在人工选择前提前写入台账。

## 如何触发

在 `env` 目录运行：

```powershell
go test ./tests -run '^TestChangedDuplicateSourceEntersReviewInbox005$' -count=20
```

## 错误信息

目标测试连续 20 次失败，关键输出为：

```text
--- FAIL: TestChangedDuplicateSourceEntersReviewInbox005
    intake_review_005_test.go:38: state="applied", want "awaiting_decision"
FAIL
```
