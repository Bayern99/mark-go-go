# GenUI view file

For `report.md`, write `.report.md.genui.json` beside the original. The app watches the file and reads it as a derived view. The host validates generated output before committing it.

- Set `version` to `2` and put the A2UI 1.0 messages in `a2ui`. Create one surface using `markgogo.dev:genui/v1`, with a tree rooted at `root`. Use identifier names such as `overviewCard` for component IDs. Follow [the file parser](../../internal/genui/update.go), [catalog definitions](../../internal/nativegenui/catalog.txt) and [component schemas](../../internal/nativegenui/surface.go).
- For a source reference, use the plain text of its heading, including the numbering and punctuation. Set `occurrence` from `1` for repeated headings. Components reference these entries by ID. The generator computes hashes from source sections, excluding reader notes. See [source matching](../../internal/nativegenui/panel.go) and [section extraction](../../internal/workspace/sections.go).

## Example

For a document with the headings `Overview`, `Metrics`, `Options`, `History` and `Next steps`:

```json
{
  "version": 2,
  "generatedAt": "2026-11-06T09:30:00Z",
  "model": "gemini-3.8-flash",
  "sources": {
    "overview": { "heading": "Overview" },
    "metrics": { "heading": "Metrics" },
    "options": { "heading": "Options" },
    "history": { "heading": "History" },
    "next": { "heading": "Next steps" }
  },
  "a2ui": [
    {
      "version": "1.0",
      "createSurface": {
        "surfaceId": "view",
        "catalogId": "markgogo.dev:genui/v1",
        "components": [
          { "id": "root", "component": "Tabs", "tabs": [
            { "title": "Summary", "child": "summary" },
            { "title": "Details", "child": "details" }
          ] },
          { "id": "summary", "component": "Column", "children": ["lead", "points", "figures"] },
          { "id": "lead", "component": "Text", "text": "Edits keep **untouched blocks** byte for byte." },
          { "id": "points", "component": "Row", "children": ["overviewCard", "nextCard"] },
          { "id": "overviewCard", "component": "Card", "child": "overviewPoints", "weight": 1 },
          { "id": "overviewPoints", "component": "KeyPoints", "title": "In short",
            "items": ["Untouched blocks keep their original Markdown bytes.", "Only the edited block is written again."],
            "sources": ["overview"] },
          { "id": "nextCard", "component": "Card", "child": "nextSteps", "weight": 1 },
          { "id": "nextSteps", "component": "Checklist", "title": "Next",
            "items": [
              { "text": "Open a real file through the host.", "done": true },
              { "text": "Generate views with an agent." }
            ],
            "sources": ["next"] },
          { "id": "figures", "component": "MetricGrid", "title": "Figures",
            "metrics": [
              { "label": "Documents edited", "value": "12" },
              { "label": "Round trips", "value": "100", "unit": "%", "change": "+4%", "trend": "up" }
            ],
            "sources": ["metrics"] },
          { "id": "details", "component": "Column", "children": ["compare", "history"] },
          { "id": "compare", "component": "ComparisonTable", "title": "Options",
            "columns": ["Option", "Size (MB)", "Native"],
            "rows": [["MyGo", "12", "Yes"], ["Electron", "180", "No"], ["Tauri", "9", "Yes"]],
            "sources": ["options"] },
          { "id": "history", "component": "Timeline", "title": "History",
            "events": [
              { "when": "March", "title": "First prototype", "detail": "Editing in Markdown Preview only." },
              { "when": "November", "title": "GenUI view mode" }
            ],
            "sources": ["history"] }
        ]
      }
    }
  ]
}
```

## Version 3

Version 3 keeps the A2UI envelope and writes each entry of `components` as one [OpenUI Lang 1.0](../../internal/openuilang/) statement. The reader still opens version 2 files.

- Set `version` to `3`, `language` to `openui-lang/1.0` and the surface's `catalogId` to `markgogo.dev:genui/v3`. The first message is `createSurface`; later `updateComponents` messages name the same `surfaceId` and replace statements by name. Statements they leave out stay.
- A statement is `name = Component(arguments)`, and the tree starts at `root`. Positional arguments come first, and parameters may then follow by name (`prop: value`, typically for optional properties, e.g. `Title("Plan", size: "xl")`), with no positional argument after a named one. Positional-only calls remain valid. Only the catalog's components and `@functions` exist. A statement with parameters, such as `kpi(label, val) = Card([Caption(label), Title(val, size: "lg")])`, defines a template that other statements call like a component; templates cannot call themselves. [The catalog](../../internal/genuikit/catalog.json) lists each component's properties in order. `Col`, `Row`, `Card`, `Form` and `Box` share the optional layout properties `gap`, `padding`, `background`, `radius`, `border`, `width`, `height`, `flex` and `align`. `gap` and `padding` count 4-point steps; a `Col` or `Card` without `gap` spaces its children like an article. In a narrow window, children stay inside their container, a `Row` or horizontal `Box` (`direction: "row"`) with flexible columns, wide blocks, titles, rigid items or several controls wraps onto more lines unless it sets `wrap` or a `width`, and a `SegmentedControl` that does not fit becomes an even grid. New properties are only added at the end.
- `Table`, `Chart`, `Icon`, `Image`, `Carousel` and `Popover` show data and media. `Icon` takes a [Phosphor](https://phosphoricons.com) name or a common lucide name. `Image` shows only an image file that the original document itself shows; other addresses show the description instead.
- `Svg` draws `G`, `Circle`, `Ellipse`, `Rect`, `Line`, `Path`, `Polyline`, `Polygon` and `SvgText` in its `viewBox`, scaled proportionally to the available width. Give the drawing a `label` for screen readers. Graphic properties take expressions and repaint when local state changes. `Path` accepts the usual absolute and relative M, L, H, V, C, S, Q, T, A and Z commands; invalid or unsupported path data leaves out only that shape and reports a readable problem.
- `Button`, `IconButton`, `Pressable`, `Form`, `Input`, `TextArea`, `Select`, `Checkbox`, `RadioGroup`, `SegmentedControl`, `Slider`, `DatePicker`, `Timer`, `Flashcard` and `Celebration` are controls. A control bound to a `$variable` changes it, and everything computed from it follows at once. What the reader changes is never written to the view file. It lasts while the view keeps its `createSurface` message, for every variable the view still declares: through an update of part of the view and through going back from one. A view with another `createSurface` message, whether generated again in full, written by a tool or restored by undoing a full generation, starts from its own values, as does a view opened again after it is closed. While part of a view is updated, a placeholder stands in for each statement being replaced and the rest stays readable; if the update fails or is cancelled, the statement shows again as it was. `@OpenUrl` opens `http`, `https` and `mailto` addresses; `@ToAssistant` does nothing in a saved view. A button's `disabled` property turns it off; an action of `null` is not an action. `@Submit(action)` checks the nearest `Form`'s current fields against their `rules` and shows what is wrong; if any field fails, no step of `action` runs. `@Submit` outside a `Form` is invalid and never runs. Plain `@Set` and `@Reset` run without checking, which is how cancel, edit and reset buttons work; inside a `Form`, an action that sends also checks the fields first. A `Button` that both opens a `Popover` and has an action runs the action, then toggles the popover; neither happens while it is disabled or while its `@Submit` check fails. List transforms (`@Toggle`, `@Append`, `@Prepend`, `@Remove`, `@RemoveAt`, `@Update`, `@Concat`) return new lists and take effect inside `@Set($var, ...)`. The steps of `Action([...])` run in order, and each step reads the writes of the steps before it.
- Expressions may call the list forms `@Each(list, "name", template)` and `@Where(list, "name", condition)`, whose loop variable exists only inside that call and inside statements and templates it reaches, as well as the catalog's 59 functions, such as `@Format`, `@Plural`, `@GroupBy` and `@AddDays`. `@Random`, `@Pick` and `@Shuffle` give a value only inside an action. Dates without a time zone are read in the reader's time zone.
- Wrap content in `Source(["sourceId"], [children])` to attribute it to entries of `sources`.
- During a full version 3 generation, the reader parses complete statements as they appear in the agent's temporary `out.json` and shows the provisional tree. It uses the same optional-property degradation as final validation. Compatible reader edits made in that provisional tree carry into the committed view when the sidecar is replaced; an option that disappears, a slider value outside the new range or a `$variable` whose declared default changes type resets to the committed view's default with a notice beside the affected control, and closing the GenUI panel before commit leaves it closed and opens at defaults next time. The sidecar is replaced only after the whole candidate passes validation; cancelling or failing discards the provisional tree and restores the previous view and its reader state. Updating part of a view continues to show the per-statement placeholder instead.
- Before validation, new generations and external-agent `write_genui_view` writes run deterministic local canonicalization: bare references to declared `$variable` names gain `$`, pure constant `$state` defaults fold to literals, minor delimiter or comma slips are fixed only when anchored to syntax diagnostics, and obvious unguarded `Form` commit buttons are wrapped in `@Submit`. Broad search-based delimiter repair is not used.
- A generated view is rejected when its syntax has any error, a state default is not a literal, a calculation fails, an action or `@Submit` is malformed or `@Submit` sits outside a `Form`, the root renders nothing, or a `Source` names an entry missing from `sources`. Otherwise it is accepted when its faulty statements number at most two, or a tenth of its statements when that is more, and its unknown properties number at most six, or half its statements when that is more. An unknown component, a missing or mistyped required property and a name that is never defined make a statement faulty. An optional property holding a value the catalog does not allow, such as a `Text` size of `"xl"`, is drawn with its default and reported: the generation run's `validation.result` trace event lists the statement, component, property and message. Degraded reports other than table-cell `Source` fallbacks (a cell `Source` drawn without its source footer) and minor cosmetic style fallbacks count as blocking. When a candidate is rejected by hard gates or has a blocking report, built-in generation triggers at most one repair turn with the most relevant diagnostics, and the repaired view is adopted only if it is strictly better without losing forms or interactivity; if repair fails, times out or does not improve an already-valid candidate, the original valid candidate is saved. External-agent `write_genui_view` enforces canonicalization and the hard validation gates directly without a repair turn. These checks apply to new generations only; a view that is already saved opens as long as its file can be read. [The catalog](../../internal/genuikit/catalog.json) decides what is valid, and its signatures and [format text](../../internal/genuikit/format.txt) make up the generation prompt, so adding a component touches the catalog and the renderer only.
- An update of part of a view (`updateComponents`) names statements to replace. It may replace those and add new ones; every other statement stays. New and replaced statements pass the same validation gates, while pre-existing issues on untouched statements of the saved view (such as existing syntax, calculation or degraded reports) are exempted. The app then adds `name = null` to the update for each statement that `root` no longer reaches, which deletes it. `$variable` declarations are never deleted, and the earlier messages stay byte for byte.

```json
{
  "version": 3,
  "language": "openui-lang/1.0",
  "generatedAt": "2026-11-21T09:30:00Z",
  "sources": {
    "overview": { "heading": "Overview" },
    "metrics": { "heading": "Metrics" },
    "history": { "heading": "History" }
  },
  "a2ui": [
    {
      "version": "1.0",
      "createSurface": {
        "surfaceId": "view",
        "catalogId": "markgogo.dev:genui/v3",
        "components": [
          "root = Col([header, lead, Divider(), points, figures, history, notes])",
          "header = Row([Title(\"Block-preserving edits\", size: \"xl\"), Spacer(), Badge(\"Stable\", color: \"success\")])",
          "lead = Source([\"overview\"], [Text(\"Edits keep **untouched blocks** byte for byte.\", size: \"lg\")])",
          "points = Grid([inShort, proof], columns: 2, minChildWidth: 240)",
          "inShort = Card([Title(\"In short\", size: \"sm\"), List([\"Untouched blocks keep their original Markdown bytes.\", \"Only the edited block is written again.\"])])",
          "proof = Card([Label(\"Check\"), Code(\"ok := bytes.Equal(before, after)\", language: \"go\"), Text([\"See\", Link(\"CommonMark\", \"https://commonmark.org\")], size: \"sm\")], variant: \"soft\")",
          "figures = Source([\"metrics\"], [Box([Text(\"12 documents, 100% round trips\", size: \"md\", weight: \"semibold\"), Caption(\"Figures are from the March run.\")], direction: \"col\", gap: 1, padding: 4, background: \"surface\", radius: \"lg\")])",
          "history = Source([\"history\"], [List([ListItem(\"First prototype\", \"Editing in Markdown Preview only.\", marker: \"March\"), ListItem(\"GenUI view mode\", \"A derived reading view.\", marker: \"November\")], timeline: true)])",
          "notes = Col([Markdown(\"### Design notes\\n\\nBlocks are compared **before** writing.\"), Quote(\"What the reader sees is what is saved.\", \"Design review\")])"
        ]
      }
    }
  ]
}
```
