// Manual checkpoints of the Matterhorn Protocol 1.1 (© 2021 PDF Association,
// PDF/UA TWG, license CC BY 4.0, https://pdfa.org/resource/the-matterhorn-protocol/).
// The texts are our own wording. The official count names 47
// human checks, the table of conditions contains 48, all of them are
// listed here. na gives the reason why an item does not apply to pdx.

export interface Check {
  id: string;
  clause: string; // ISO 14289-1
  text: string;
  na?: string;
}

const noJS = "pdx writes no JavaScript";
const noMedia = "pdx embeds no audio or video content";
const noOCR = "pdx creates text, no OCR";

export const checks: Check[] = [
  { id: "01-001", clause: "7.1-1", text: "Nothing decorative is tagged as content." },
  { id: "01-002", clause: "7.1-1", text: "No real content is marked as decoration (artifact)." },
  { id: "01-006", clause: "7.1-2", text: "Type and attributes of every structure element fit the content." },
  { id: "02-002", clause: "7.1-3", text: "Custom structure types are mapped sensibly to standard types.", na: "pdx only uses standard types" },
  { id: "03-001", clause: "7.1-5", text: "No action causes flicker.", na: noJS },
  { id: "03-002", clause: "7.1-5", text: "No multimedia content flickers.", na: noMedia },
  { id: "03-003", clause: "7.1-5", text: "No JavaScript action causes flicker.", na: noJS },
  { id: "04-001", clause: "7.1-6", text: "Information is not conveyed by contrast, color, format or position alone." },
  { id: "05-001", clause: "7.1-7", text: "Audio content in media has a text alternative.", na: noMedia },
  { id: "05-002", clause: "7.1-7", text: "Audio annotations have a text alternative.", na: noMedia },
  { id: "05-003", clause: "7.1-7", text: "Beeps from JavaScript have an alternative.", na: noJS },
  { id: "06-004", clause: "7.1-8", text: "The title (dc:title) clearly describes the document." },
  { id: "08-001", clause: "7.1-10", text: "Text recognized by OCR is largely free of errors.", na: noOCR },
  { id: "08-002", clause: "7.1-10", text: "Text recognized by OCR is tagged.", na: noOCR },
  { id: "09-001", clause: "7.2-1", text: "The tags are in logical reading order." },
  { id: "09-002", clause: "7.2-1", text: "The nesting of the structure elements makes sense for the content." },
  { id: "09-003", clause: "7.2-1", text: "Every structure type fits the content it marks." },
  { id: "11-007", clause: "7.2-3", text: "The stated language matches the text." },
  { id: "12-001", clause: "7.2-4", text: "Stretched characters (such as brackets across several lines) are represented properly." },
  { id: "13-001", clause: "7.3-1", text: "Graphics with meaning are tagged as a figure." },
  { id: "13-002", clause: "7.3-1", text: "A link on a meaningful background has an alternative text." },
  { id: "13-003", clause: "7.3-2", text: "Captions are tagged as a caption." },
  { id: "13-005", clause: "7.3-4", text: "ActualText is not used where an alternative text is meant." },
  { id: "13-006", clause: "7.3-5", text: "Graphics that only have meaning as a group are tagged together." },
  { id: "13-007", clause: "7.3-6", text: "Where possible a more accessible representation is used (text instead of an image of text)." },
  { id: "13-008", clause: "7.3-4", text: "A figure that represents text has ActualText." },
  { id: "14-001", clause: "7.4-1", text: "Headings are tagged as a heading." },
  { id: "14-004", clause: "7.4.3-1", text: "Numbered headings use Arabic numerals (H1 to H6)." },
  { id: "14-005", clause: "7.4.3-1", text: "A seventh or deeper outline level is marked properly." },
  { id: "15-001", clause: "7.5-1", text: "Row headers are tagged as header cells." },
  { id: "15-002", clause: "7.5-1", text: "Column headers are tagged as header cells." },
  { id: "15-004", clause: "7.5-3", text: "Only real tables are tagged as a table, no layout grids." },
  { id: "15-005", clause: "7.5-2", text: "Every cell can be assigned unambiguously to its header cells." },
  { id: "16-001", clause: "7.6-1", text: "Ordered lists state their numbering." },
  { id: "16-002", clause: "7.6-1", text: "The numbering of an ordered list matches the labels." },
  { id: "16-003", clause: "7.6-2", text: "What is a list is tagged as a list." },
  { id: "17-001", clause: "7.7-1", text: "Mathematical expressions are tagged as a formula." },
  { id: "18-001", clause: "7.8-1", text: "Headers and footers are marked as pagination." },
  { id: "18-002", clause: "7.8-1", text: "Header and footer artifacts are classified correctly." },
  { id: "19-001", clause: "7.9-1", text: "Footnotes and endnotes are tagged as a note." },
  { id: "19-002", clause: "7.9-1", text: "Cross-references are tagged as a reference." },
  { id: "22-001", clause: "7.12-1", text: "Article threads follow the logical reading order.", na: "pdx creates no article threads" },
  { id: "24-001", clause: "7.14-1", text: "Non-interactive forms are tagged properly.", na: "pdx creates no non-interactive forms" },
  { id: "28-001", clause: "7.18.1-2", text: "Annotations (such as links) are at the right place in the reading order." },
  { id: "28-003", clause: "7.18.1-3", text: "Purely presentational annotations are not tagged as content.", na: "pdx only creates link annotations" },
  { id: "28-013", clause: "7.18.5-3", text: "Image maps (IsMap) have a text alternative.", na: "pdx creates no image maps" },
  { id: "29-001", clause: "7.19-1", text: "No script requires specific timings for keystrokes.", na: noJS },
  { id: "31-010", clause: "7.21.4.1-2", text: "Embedded fonts may legally be embedded." },
];
