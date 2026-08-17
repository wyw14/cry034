## Bug 是什么

备份恢复入口不能识别清单内容被篡改的情况。只修改 `committed_offset` 并保留原 checksum 后，篡改后的备份仍会被当作有效备份接受。

## 如何触发

导出一份有效备份清单，把其中的 `committed_offset` 从 `2` 改为 `1`，保持 checksum 不变，然后运行：

```bash
go test ./tests -run '^TestBackupRejectsTamperedCommittedOffset003$' -count=20
```

## 错误信息

测试失败，报告 `tampered backup was accepted with committed_offset=1 and checksum="61"`。被修改恢复边界的备份没有被拒绝。
