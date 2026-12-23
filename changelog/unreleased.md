# Changelog — Unreleased

### 🚀 Updates

- Lists of objects, such as `ingress` of `aws_security_group`, accept one attribute at a time: `ingress[0].from_port=443`.
  The attributes you leave out are filled with `null`, and the output names them.
  ([#13](https://github.com/terra-plus/terraplus/issues/13))

### 🐛 Fixes

- The value suggested for a list or map now fits the type of the field.
  ([#13](https://github.com/terra-plus/terraplus/issues/13))
