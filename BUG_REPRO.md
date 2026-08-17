## Bug 是什么

迁移任务在已有 checkpoint 后恢复时，没有拒绝内容已经变化的数据包。同一个执行批次会把首次上传和后续覆盖上传的数据混合写入台账，并继续推进 checkpoint。

## 如何触发

让迁移任务提交第一段并在第二段失败，随后以相同 package ID 上传内容不同但行数相同的数据包，再恢复原执行批次并运行：

```bash
go test ./tests -run '^TestResumeRejectsChangedPackageAfterCheckpoint002$' -count=20
```

## 错误信息

测试失败，报告 `resume accepted a package whose content changed after the checkpoint`。恢复操作接受了 checkpoint 之后内容发生变化的数据包。
