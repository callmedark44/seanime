# Code

## Offcanvas panels

`tray.offcanvas` renders a side panel with plugin-provided content.

```js
let panelOpen = false
ctx.registerEventHandler("panel-toggled", (event) => {
    panelOpen = event.open
    tray.update()
})

const panel = tray.offcanvas({
    trigger: tray.button("Open details"),
    title: "Details",
    description: "Extra information",
    side: "right", // top, right, bottom, left
    size: "md",    // sm, md, lg, xl, full
    open: panelOpen,
    onOpenChange: "panel-toggled",
    items: [tray.text("Panel content")],
    footer: [tray.text("Footer content")],
})
```

`onOpenChange` is the name of an event handler registered with `ctx.registerEventHandler`.
For controlled usage, pass `open` and update it from the handler as shown above.

## Manga watcher support

Manga auto-download polls the chapter list of the provider selected for each manga (or the
server default provider). Provider extensions do not need a separate watcher API, but their
chapter output must be watcher-friendly:

- `ChapterDetails.ID` must be stable for the same chapter across refreshes.
- `ChapterDetails.Chapter` must contain the numeric chapter number (`"12"`, `"12.5"`). Specials
  such as `"S1"` are ignored by auto-download.
- Return the complete chapter list, newest and oldest, not only the latest chapter.
- Keep provider authentication inside the extension; the downloader calls the normal provider
  interface.

Because each manga can select its own provider in the manga reader, a plugin can offer a
different source per series without changing global settings. A plugin that discovers chapters
outside the normal provider refresh should expose them through `GetChapters` so the next poll
sees them.

## Dev notes for the plugin UI

Avoid
```go
func (d *DOMManager) getElementChildren(elementID string) []*goja.Object {

	// Listen for changes from the client
	eventListener := d.ctx.RegisterEventListener(ClientDOMElementUpdatedEvent)
	defer d.ctx.UnregisterEventListener(eventListener.ID)
	payload := ClientDOMElementUpdatedEventPayload{}

	doneCh := make(chan []*goja.Object)

	go func(eventListener *EventListener) {
		for event := range eventListener.Channel {
			if event.ParsePayloadAs(ClientDOMElementUpdatedEvent, &payload) {
				if payload.Action == "getChildren" && payload.ElementId == elementID {
					if v, ok := payload.Result.([]interface{}); ok {
						arr := make([]*goja.Object, 0, len(v))
						for _, elem := range v {
							if elemData, ok := elem.(map[string]interface{}); ok {
								arr = append(arr, d.createDOMElementObject(elemData))
							}
						}
						doneCh <- arr
						return
					}
				}
			}
		}
	}(eventListener)

	d.ctx.SendEventToClient(ServerDOMManipulateEvent, &ServerDOMManipulateEventPayload{
		ElementId: elementID,
		Action:    "getChildren",
		Params:    map[string]interface{}{},
	})
	timeout := time.After(4 * time.Second)

	select {
	case <-timeout:
		return []*goja.Object{}
	case res := <-doneCh:
		return res
	}
}
```

In the above code
```go
arr = append(arr, d.createDOMElementObject(elemData))
```
Uses the VM so it should be scheduled.
```go
d.ctx.ScheduleAsync(func() error {
	arr := make([]*goja.Object, 0, len(v))
	for _, elem := range v {
		if elemData, ok := elem.(map[string]interface{}); ok {
			arr = append(arr, d.createDOMElementObject(elemData))
		}
	}
	return nil
})
```

However, getElementChildren() might be launched in a scheduled task.
```ts
ctx.registerEventHandler("test", () => {
    const el = ctx.dom.queryOne("#test")
    el.getChildren()
})
```

And since getElementChildren() is coded "synchronously" (without promises), it will block the task
until the timeout and won't run its own task.
You'll end up with something like this:

```txt
> event received
> timeout
> processing scheduled task
> sending task
```

Conclusion: Prefer promises when possible. For synchronous functions, avoid scheduling tasks inside them.
