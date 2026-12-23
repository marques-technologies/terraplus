# Changelog — Unreleased

### 🚀 Updates

- `add --data`: generate data sources of any provider, with the conflict rules of resources. Over MCP, `preview_add`
  takes `data: true`. ([#17](https://github.com/terra-plus/terraplus/issues/17))
- `add --count` and `add --for-each`: create several instances of a resource or data source, using `count.index`,
  `each.key` and `each.value` in `--expr`. Over MCP, `preview_add` takes `count` and `for_each`.
  ([#19](https://github.com/terra-plus/terraplus/issues/19))

### 🐛 Fixes

- A reference to an attribute of a data source with `count` or `for_each` now asks which instance, as for resources.
  ([#19](https://github.com/terra-plus/terraplus/issues/19))
