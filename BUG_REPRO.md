## Bug 是什么

迁移方案完成预演后，如果管理员发布同一模板的新修订版并改变字段结构，旧方案仍然可以直接确认并开始执行，没有要求重新预演。

## 如何触发

使用已发布模板完成迁移方案预演，随后保持模板 ID 和发布状态不变，提升版本号并替换字段定义，再确认原方案并运行：

```bash
go test ./tests -run '^TestConfirmRejectsTemplateChangedAfterPreview004$' -count=20
```

## 错误信息

测试失败，报告 `confirmation accepted a template revision that differs from the preview`。与预演时版本和字段结构不同的模板修订版仍被确认入口接受。
