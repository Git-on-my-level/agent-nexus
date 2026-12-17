/**
 * Whether a visual report is being prepared for export (print or a
 * standalone HTML file).
 *
 * While `expanded` is true, report layouts render every tab one after
 * another under its own heading, open every disclosure, ignore the reader's
 * project and freshness filters and unfold phone-folded panels, so what is
 * captured is the whole report rather than the view the reader happened to
 * have open. One export runs at a time, so a single shared flag is enough.
 */
export const reportExport = $state({ expanded: false });
