---
name: Vue.js Guide
version: 3.5
description: Deep dive into Vue reactivity
tags:
  - vue
  - guide
---

# Reactivity

Vue's reactivity system tracks JavaScript state changes and re-renders
only the parts of the DOM that depend on them.

## Watchers

Watchers run side effects whenever a tracked source changes.

### watchEffect

`watchEffect` runs immediately and re-runs when any dependency read
inside it changes.

#### Cleanup

Cleanup functions detach listeners before the effect re-runs.

##### Immediate

The first run happens before the first render.

###### Notes

Level six marks reference footnotes that rarely change.
