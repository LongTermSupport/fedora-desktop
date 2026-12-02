## 21:24 · action · — — R33: ask-human says markdown renders

R33 fixed. Red first: `TestAskHumanSkeletonPrintsTheForm` and `TestHelpAskHumanSaysMarkdownRenders`
failed on the old texts; green after the skeleton's `Context:` placeholder and `help ask-human`
said the questions room renders markdown. Defence Before Fix: no detector can say a text should
name its renderer; the tests hold this instance (reason in REGISTER R33). ccy 3.124.153,
container 2.84.129.
