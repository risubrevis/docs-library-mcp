---
name: Code Cookbook
version: "1.2"
description: A collection of runnable examples
tags:
  - code
  - examples
---

# Introduction

Examples use both fence styles.

## Go basics

```go
func main() {
    fmt.Println("hi")  // # inside a fence
}
```

## Shell recipes

### Quoted heredoc

~~~bash
# set -euo pipefail
cat <<'EOF'
## looks like a heading
EOF
~~~

### Backticks inside tildes

~~~bash
echo `date`
```
not a closing fence
```
~~~

## Data formats

```json
{
  "name": "demo"
}
```
