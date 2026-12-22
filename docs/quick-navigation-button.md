# Moving and styling the Quick navigation button

Quick injects its navigation badge into hosted pages as `#__quick_nav`. You can
override its appearance in your site's CSS. For example, this site's
`quick_site/css/components.css` moves it to the bottom-right corner and changes
the visible label:

```css
#__quick_nav {
  top: auto !important;
  right: var(--space-2) !important;
  bottom: var(--space-2) !important;
  left: auto !important;
  font-size: 0 !important;
}

#__quick_nav::after {
  content: "Quick";
  font: 600 var(--text-xs) / 1 var(--font-mono);
}
```

Change the offsets to place the badge elsewhere; reset the opposite edges to
`auto` so the original positioning does not conflict. The `!important`
declarations override Quick's positioning and text-size styles. Replace the
variables with your site's tokens or CSS values. To restyle other properties,
such as color, background, border, or padding, add declarations to the same
selector, using `!important` only when needed to override Quick's styles.

The zero font size hides the original visible text; `::after` supplies the
replacement label. Keep the original control and its navigation behavior intact,
and check its accessible name if changing the label. Quick injects the badge on
the hosted site, so check the deployed page in an authenticated browser at both
desktop and mobile sizes, including keyboard focus. A local static preview may
not show it. Quick's injected markup and styles may change, so revisit these
overrides if the badge stops matching.
