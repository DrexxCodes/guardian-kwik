# 0006 Standard library only for v0.1
Status: accepted. No third party modules: a tiny YAML subset parser (`internal/yamlmini`), a small command framework (`internal/cli`) and `crypto/pbkdf2` (Go 1.24). Each is isolated so Cobra or a full YAML library can replace it later.
