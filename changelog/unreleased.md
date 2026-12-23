# Changelog — Unreleased

### 🚀 Updates

- `add --data`: generate data sources of any provider, with the conflict rules of resources. Over MCP, `preview_add`
  takes `data: true`. ([#17](https://github.com/terra-plus/terraplus/issues/17))
- `add --count` and `add --for-each`: create several instances of a resource or data source, using `count.index`,
  `each.key` and `each.value` in `--expr`. Over MCP, `preview_add` takes `count` and `for_each`.
  ([#19](https://github.com/terra-plus/terraplus/issues/19))
- Provider schemas are cached in your cache directory, so commands after the first one are much faster: from 5.9 to 0.8
  seconds with `hashicorp/aws`. `TERRAPLUS_NO_CACHE=1` turns the cache off.
  ([#21](https://github.com/terra-plus/terraplus/issues/21))

### 🐛 Fixes

- A reference to an attribute of a data source with `count` or `for_each` now asks which instance, as for resources.
  ([#19](https://github.com/terra-plus/terraplus/issues/19))
