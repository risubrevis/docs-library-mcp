---
name: Parser Notes
version: "0.1"
---

# Fenced code

Hash lines inside fences are plain content, never headings.

## Backtick fences

A Python snippet whose comment looks like a heading:

```python
# this is a comment
def main():
    print("hello")
```

## Tilde fences

~~~python
# not a heading either
print("still inside")
~~~

## Indented fences

Indented by three spaces and still a fence:

   ```bash
   # comment inside an indented fence
   echo done
   ```

## Longer marker closes shorter opener

`````
```
nested-looking lines

# even this is not a heading
```
`````
