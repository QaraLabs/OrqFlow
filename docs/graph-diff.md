# Native graph diff

`orqc diff` compares two native `.orq.json` workflow definitions before deployment and writes a JSON summary:

```sh
orqc diff before.orq.json after.orq.json
```

The result separates `executableChanged` from `presentationChanged` and lists each changed JSON pointer with its kind and before/after values. Outgoing edge order remains significant because it can change routing. Titles, descriptions, and positions are presentation changes. The command currently accepts native `.orq.json` files only; `.orq` contracts and BPMN source comparison are not handled by this command.
