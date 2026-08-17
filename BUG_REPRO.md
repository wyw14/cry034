## Bug 是什么

迁移执行会忽略映射向导中已经配置的单位换算和枚举映射。旧版采集包中的华氏温度和状态编码被直接写入目标台账，只有缺省值规则仍然生效。

## 如何触发

为同一行配置华氏度到摄氏度的单位换算、`A` 到 `active` 的枚举转换以及缺省备注，然后执行：

```bash
go test ./tests -run '^TestMigrationAppliesMappingConversions001$' -count=20
```

## 错误信息

测试失败。目标台账实际得到 `temperature_c=68`、`condition=A` 和缺省备注，而预期温度为 `20`、状态为 `active`。
