# Message codes

Generated with `make messages` from the source code, do not edit by hand.

Every message of pdx has a code. It stays the same across versions, the text
may change. A new message gets a new code, a removed code is not reused.

- The command line prints `12:5: PDX-FO-111: text`, with line and column where known and
  the ID of the template element in square brackets.
- `pdx check --format json` has the code in the field `Code`.
- The server has it in the field `code` of the problem and of every finding.
- Go programs read it with `msg.Code(err)`.

If a message wraps another one, the code of the inner message applies, because
it names the cause. An ellipsis (…) stands for a value.

## Command line (PDX-CLI)

| Code | Message | Explanation |
| --- | --- | --- |
| PDX-CLI-101 | --creation-date "…" is not an RFC 3339 date | Give the date like 2026-01-31T12:00:00Z. |
| PDX-CLI-102 | SOURCE_DATE_EPOCH "…" is not a number | SOURCE_DATE_EPOCH takes seconds since 1970-01-01 UTC. |
| PDX-CLI-103 | --attach "…": expected FILE:RELATIONSHIP:MIME or FILE:RELATIONSHIP:MIME:DESCRIPTION | The relationship is one of Source, Data, Alternative, Supplement and Unspecified. |
| PDX-CLI-104 | --attach: … | The file to attach cannot be read, the cause follows. |
| PDX-CLI-105 | signer "…" does not have the form KIND:LOCATION, for example pkcs12:file.p12 | Name the kind of key before the colon. |
| PDX-CLI-106 | unknown signer kind "…", allowed are pkcs12 and remote | Use pkcs12:FILE for a key file and remote:URL for a signing service. |
| PDX-CLI-151 | no password: set … or run in a terminal | The password never comes from an argument, because other users of the machine could read it. |
| PDX-CLI-152 | prompt without echo not possible, set … | The terminal does not allow hidden input. |
| PDX-CLI-201 | expected exactly one PDF file and --template |  |
| PDX-CLI-202 | expected exactly one input file |  |
| PDX-CLI-203 | --lang and --fo only apply with --template | These options belong to templates. |
| PDX-CLI-204 | expected exactly one PDF file |  |
| PDX-CLI-205 | unknown command "…" | pdx without a command lists all commands. |
| PDX-CLI-206 | unknown format "…" |  |
| PDX-CLI-207 | expected exactly one PDF file and --signer |  |
| PDX-CLI-208 | expected exactly one template (ZIP or directory) | A template is a ZIP package or a directory with template.xml. |
| PDX-CLI-209 | expected exactly one template.xml |  |
| PDX-CLI-210 | expected exactly one template directory |  |

## General (PDX-GEN)

| Code | Message | Explanation |
| --- | --- | --- |
| PDX-GEN-101 | the creation date is missing | Set Options.CreationDate. The library never uses the current time by itself, so that the same input yields the same bytes. |
| PDX-GEN-190 | …: … | Context for the file, the cause follows. |
| PDX-GEN-191 | …:… | Context for the file and position, the cause follows. |

## XSL-FO: reading, properties and layout (PDX-FO)

| Code | Message | Explanation |
| --- | --- | --- |
| PDX-FO-101 | XML not well-formed: … | The FO file is not XML. The position comes from the parser. |
| PDX-FO-102 | the document has too many nodes | Protection against excessive input. Split the document. |
| PDX-FO-103 | more than one root element |  |
| PDX-FO-104 | the root element must be fo:root, found … |  |
| PDX-FO-105 | nested deeper than … levels | Protection against excessive input. Reduce the nesting. |
| PDX-FO-106 | fo:… must not be inside a foreign element | Foreign elements are only allowed where FO provides for them, for example in fo:instream-foreign-object. |
| PDX-FO-107 | fo:… must not contain text | Put the text in an fo:block. |
| PDX-FO-108 | the document is empty |  |
| PDX-FO-109 | character encoding "…" is not supported, allowed are UTF-8, UTF-16, ISO-8859-1 and windows-1252 | Save the file as UTF-8. |
| PDX-FO-110 | fo:marker is not allowed in fo:… | fo:marker is only allowed as the first child of block-level objects. |
| PDX-FO-111 | fo:… is not supported | pdx implements a subset of XSL-FO 1.1, the README lists the elements. |
| PDX-FO-112 | fo:… is not allowed in fo:… | The content model of XSL-FO 1.1 does not allow this child here. |
| PDX-FO-113 | …="…": text from right to left is not supported | pdx sets text from left to right only. Ignoring the property would set the text in the wrong order. |
| PDX-FO-201 | …: … | The property before the colon has an invalid value, the cause follows. |
| PDX-FO-202 | must not be negative | A font size of 0 or less is not allowed. |
| PDX-FO-203 | invalid value "…" | The property does not know this value. |
| PDX-FO-204 | value "…" not understood | The shorthand contains a part that fits none of its properties. |
| PDX-FO-205 | value "…" is not supported | XSL-FO knows the value, pdx does not implement it. |
| PDX-FO-206 | unknown line style "…" | Allowed are none, hidden, solid, double, dotted, dashed, groove, ridge, inset and outset. |
| PDX-FO-207 | margin: … | One of the values of the shorthand is invalid. |
| PDX-FO-208 | expression "…" yields a number instead of a length | Add a unit, for example 12pt. |
| PDX-FO-209 | proportional-column-width is only allowed on fo:table-column |  |
| PDX-FO-210 | column-width "…" is not a length | Give a length, a percentage or proportional-column-width(). |
| PDX-FO-211 | unexpected "…" in expression "…" |  |
| PDX-FO-212 | addition of a number and a proportion in "…" | Numbers and proportions cannot be mixed in sums. |
| PDX-FO-213 | addition of a number and a length in "…" | Add a unit to the number. |
| PDX-FO-214 | product of two lengths in "…" | One factor of a product must be a number. |
| PDX-FO-215 | division by 0 in "…" |  |
| PDX-FO-216 | number divided by a length in "…" | Only a length can be divided by a number or a length. |
| PDX-FO-217 | invalid number "…" |  |
| PDX-FO-218 | closing parenthesis is missing in "…" |  |
| PDX-FO-219 | unknown value "…" | The expression contains a name that is neither a function nor a known value. |
| PDX-FO-220 | argument list of … is not closed |  |
| PDX-FO-221 | expression "…" is incomplete |  |
| PDX-FO-222 | … expects … arguments |  |
| PDX-FO-223 | …() is only allowed within fo:list-item | Only list items provide the reference for label-end() and body-start(). |
| PDX-FO-224 | proportional-column-width expects a positive number |  |
| PDX-FO-225 | … with different kinds | The arguments of min() and max() must be of the same kind. |
| PDX-FO-226 | function …() is not supported | pdx knows abs, body-start, ceiling, floor, label-end, max, min, proportional-column-width and round. |
| PDX-FO-227 | empty length |  |
| PDX-FO-228 | percentage "…" is not allowed here | The property has no reference for percentages. |
| PDX-FO-229 | invalid percentage "…" |  |
| PDX-FO-230 | invalid length "…" |  |
| PDX-FO-231 | length "…" without unit | A length needs a unit such as pt, mm, cm, in, pc, px or em. Only 0 works without. |
| PDX-FO-232 | unknown unit "…" in "…" | Allowed are pt, mm, cm, in, pc, px and em. |
| PDX-FO-233 | invalid color "…" | Allowed are #rgb, #rrggbb, rgb(), rgb-icc() and the color names. |
| PDX-FO-234 | unknown color "…" |  |
| PDX-FO-235 | expected 1 to 4 values, found … |  |
| PDX-FO-301 | internal-destination "…" refers to no ID in the document | Set id on the target of the link. |
| PDX-FO-302 | ref-id "…" refers to no ID in the document | Set id on the object whose page number is cited. |
| PDX-FO-303 | page numbers not stable after … passes | Page numbers change the layout again in every pass. Give the page number a fixed width or reserve space. |
| PDX-FO-304 | id "…" is a duplicate, first at … | Every id may occur only once in the document. |
| PDX-FO-305 | fo:layout-master-set is missing before fo:page-sequence |  |
| PDX-FO-306 | fo:root contains no fo:page-sequence |  |
| PDX-FO-307 | master-name is missing |  |
| PDX-FO-308 | master-name "…" is a duplicate |  |
| PDX-FO-309 | page size …x… pt is invalid | page-width and page-height must be positive and at most 14400 pt. |
| PDX-FO-310 | fo:region-body is missing |  |
| PDX-FO-311 | fo:region-body has a negative size, the margins are too large | Reduce margin of the page master or of fo:region-body. |
| PDX-FO-312 | image "…": … | The image cannot be read, the cause follows. |
| PDX-FO-313 | … | Context for the position, the cause follows. |
| PDX-FO-314 | fo:bookmark without internal-destination or external-destination |  |
| PDX-FO-315 | unknown extension pdx:… | The namespace of pdx knows attachment, barcode and form-field. |
| PDX-FO-316 | pdx:attachment: src is missing |  |
| PDX-FO-317 | pdx:attachment: mime-type is missing |  |
| PDX-FO-318 | pdx:attachment "…": … |  |
| PDX-FO-319 | fo:instream-foreign-object only supports svg:svg, pdx:barcode and pdx:form-field | Other vocabularies are not supported. |
| PDX-FO-320 | fo:instream-foreign-object is empty |  |
| PDX-FO-321 | module-width is invalid |  |
| PDX-FO-322 | bar-height is invalid |  |
| PDX-FO-323 | pdx:form-field: unknown field type "…" |  |
| PDX-FO-324 | pdx:form-field: name "…" is missing or contains a dot | Every field needs a name. The dot is the separator of field hierarchies in PDF. |
| PDX-FO-325 | pdx:form-field: max-length "…" is not a positive number |  |
| PDX-FO-326 | pdx:form-field: radio button without export | Every radio button needs the value it stands for. |
| PDX-FO-327 | … "…" is invalid for a form field |  |
| PDX-FO-328 | fo:retrieve-marker is only allowed in fo:static-content |  |
| PDX-FO-329 | fo:retrieve-table-marker is only allowed in fo:table-header and fo:table-footer |  |
| PDX-FO-330 | src is missing |  |
| PDX-FO-331 | the image has no size | Set content-width or content-height, or give the image a resolution. |
| PDX-FO-332 | …: … | The length before the colon is invalid, the cause follows. |
| PDX-FO-333 | fo:basic-link without internal-destination or external-destination |  |
| PDX-FO-334 | ref-id is missing |  |
| PDX-FO-335 | … is not supported in a paragraph | Move the object out of the inline content, or into an fo:block. |
| PDX-FO-336 | leader-length: … |  |
| PDX-FO-337 | leader-pattern "…" is invalid |  |
| PDX-FO-338 | retrieve-class-name is missing |  |
| PDX-FO-339 | retrieve-position "…" is invalid |  |
| PDX-FO-340 | retrieve-position-within-table "…" is invalid |  |
| PDX-FO-341 | fo:repeatable-page-master-alternatives without fo:conditional-page-master-reference |  |
| PDX-FO-342 | fo:page-sequence-master without sub-sequence |  |
| PDX-FO-343 | maximum-repeats "…" is invalid |  |
| PDX-FO-344 | master-reference "…" refers to no fo:simple-page-master |  |
| PDX-FO-345 | page master "…" not found | master-reference must name an fo:simple-page-master or fo:page-sequence-master. |
| PDX-FO-346 | no fo:conditional-page-master-reference matches page … | Add an alternative without conditions as the last one. |
| PDX-FO-347 | page sequence exhausted at page …, the sub-sequences do not suffice | Raise maximum-repeats, or let the last sub-sequence repeat without a limit. |
| PDX-FO-348 | scheme "…" is not supported, only local files | pdx loads nothing over the network. Store the file locally. |
| PDX-FO-349 | initial-page-number "…" is not supported | Allowed are auto, auto-odd, auto-even and a positive number. |
| PDX-FO-350 | flow-name "…" is a duplicate |  |
| PDX-FO-351 | more than one fo:flow |  |
| PDX-FO-352 | fo:flow is missing |  |
| PDX-FO-353 | flow-name "…" does not match the region "…" | flow-name must be the region-name of a region of the page master. |
| PDX-FO-354 | force-page-count "…" is invalid |  |
| PDX-FO-355 | fo:table without columns and cells |  |
| PDX-FO-356 | column-width: … |  |
| PDX-FO-357 | the cell does not fit into the … columns of the table | Check number-columns-spanned and the number of columns. |
| PDX-FO-358 | the cell overlaps another cell | Check number-columns-spanned, number-rows-spanned and column-number. |
| PDX-FO-359 | border-separation: … |  |
| PDX-FO-360 | fo:list-item needs fo:list-item-label and fo:list-item-body |  |
| PDX-FO-391 | fo:footnote is not allowed in … | Footnotes belong into the flow. In static content, markers, other footnotes and absolutely positioned containers there is no page area for them. |
| PDX-FO-392 | fo:footnote has no fo:footnote-body | fo:footnote consists of the citation in fo:inline and the text in fo:footnote-body. |
| PDX-FO-393 | column-count "…" is invalid |  |
| PDX-FO-394 | … columns with a gap of … pt do not fit into the region body | Reduce column-count or column-gap, or widen the region. |
| PDX-FO-395 | pdx:form-field: text from right to left is not supported: "…" | pdx sets text from left to right only. |
| PDX-FO-398 | no resolver configured, … cannot be read | The program was started without access to files. |
| PDX-FO-401 | fo:…: XSL-FO has no property … | Probably a typing error. The property is ignored. |
| PDX-FO-402 | …="…" is not supported on fo:… and has no effect | The document is typeset as if the property were missing. --strict turns this warning into an error. |
| PDX-FO-403 | the element … of the namespace … has no effect here | Foreign elements only have an effect in fo:declarations and fo:instream-foreign-object. |
| PDX-FO-404 | the attribute … of the namespace … has no effect | The attribute is an extension of another formatter. |
| PDX-FO-405 | drawing "…" is incomplete, not supported: … |  |
| PDX-FO-406 | hyphenate="true" has no effect, there is no hyphenation for the language "…" | The words are not broken. See the README for the languages with hyphenation. |
| PDX-FO-407 | hyphenate="true" has no effect without a language | The words are not broken. Set xml:lang or language on fo:root or the element. |
| PDX-FO-491 | line breaking without a line width | The paragraph has no width, check indents and column widths. |

## Fonts and hyphenation (PDX-FONT)

| Code | Message | Explanation |
| --- | --- | --- |
| PDX-FONT-101 | font … must not be embedded according to its license (OS/2 fsType) | The manufacturer forbids embedding. PDF/A requires it, so choose another font. |
| PDX-FONT-102 | subset of …: … | The font file is probably damaged, the cause follows. |
| PDX-FONT-103 | subset of …: the CFF table could not be built |  |
| PDX-FONT-104 | subset of …: glyph … is missing |  |
| PDX-FONT-105 | font …, glyphs …: … |  |
| PDX-FONT-106 | font not readable: … |  |
| PDX-FONT-107 | font not readable: … |  |
| PDX-FONT-108 | font incomplete: table … is missing |  |
| PDX-FONT-109 | the font has neither glyf nor CFF outlines (CFF2 and bitmap fonts are not supported) | Use a TrueType font or an OpenType font with CFF outlines. |
| PDX-FONT-110 | font incomplete: unitsPerEm or cmap is missing |  |
| PDX-FONT-111 | the shaper cannot be initialized: … |  |
| PDX-FONT-112 | font family "…" not found | Add the font with --font or under assets/ of the template, or use sans-serif, serif or monospace. |
| PDX-FONT-113 | built-in font …: … |  |
| PDX-FONT-114 | shaping with … failed: … |  |
| PDX-FONT-115 | shaper for …: … |  |
| PDX-FONT-116 | font … has CFF outlines, form fields need a TrueType font | Choose a TrueType font for form fields. |
| PDX-FONT-117 | text from right to left is not supported, found U+… in "…" | pdx sets text from left to right only. Hebrew, Arabic and other scripts from right to left would come out in the wrong order. |
| PDX-FONT-190 | see explanation | The font lacks characters, and the built-in fonts do not have them either. PDF/A forbids the replacement glyph. Add a font that contains them. |
| PDX-FONT-201 | hyphenation pattern "…" without letters |  |
| PDX-FONT-202 | hyphenation patterns …: … |  |

## Images (PDX-IMG)

| Code | Message | Explanation |
| --- | --- | --- |
| PDX-IMG-101 | image format not supported, expected JPEG, PNG, GIF or SVG | The type is recognized by content, not by the file extension. |
| PDX-IMG-102 | GIF: … |  |
| PDX-IMG-103 | GIF: …x… pixels are too large | Reduce the image. |
| PDX-IMG-104 | JPEG: marker expected at position … |  |
| PDX-IMG-105 | JPEG: segment truncated |  |
| PDX-IMG-106 | JPEG: lossless JPEG is not supported by PDF | Save the image as baseline or progressive JPEG. |
| PDX-IMG-107 | JPEG: SOF segment too short |  |
| PDX-IMG-108 | JPEG: … color components are not supported |  |
| PDX-IMG-109 | JPEG: … bits per component are not supported | Save the image with 8 bits per component. |
| PDX-IMG-110 | JPEG: width or height is 0 |  |
| PDX-IMG-111 | JPEG: no SOF segment before the image data |  |
| PDX-IMG-112 | JPEG: no SOF segment found |  |
| PDX-IMG-113 | PNG: … |  |
| PDX-IMG-114 | PNG: …x… pixels are too large | Reduce the image. |
| PDX-IMG-115 | JPEG: the CMYK image cannot be decoded: … |  |
| PDX-IMG-116 | JPEG: …x… pixels are too large to convert from CMYK to sRGB |  |

## SVG (PDX-SVG)

| Code | Message | Explanation |
| --- | --- | --- |
| PDX-SVG-101 | SVG: not well-formed: … |  |
| PDX-SVG-102 | SVG: the elements are nested too deeply | The limit protects against drawings that take too much time or memory. |
| PDX-SVG-103 | SVG: the root element is not svg | The file or fo:instream-foreign-object must contain an svg:svg. |
| PDX-SVG-104 | SVG: the size is missing, expected width and height or viewBox | Give width and height or a viewBox on the svg element. |
| PDX-SVG-105 | SVG: stroke-dasharray has too many values | The limit protects against drawings that take too much time or memory. |
| PDX-SVG-106 | SVG: the element "…" contains itself through use | A use element must not contain itself, not even through other elements. |
| PDX-SVG-107 | SVG: the drawing has more than … elements or … points | The limit protects against drawings that take too much time or memory. |

## Barcodes (PDX-BAR)

| Code | Message | Explanation |
| --- | --- | --- |
| PDX-BAR-101 | QR code without content |  |
| PDX-BAR-102 | QR code: … |  |
| PDX-BAR-103 | GiroCode: … |  |
| PDX-BAR-104 | DataMatrix without content |  |
| PDX-BAR-105 | DataMatrix: … |  |
| PDX-BAR-106 | Code 128 without content |  |
| PDX-BAR-107 | Code 128: … |  |
| PDX-BAR-108 | unknown barcode type "…", allowed are qr, datamatrix, code128 and girocode |  |
| PDX-BAR-109 | unknown error correction level "…", allowed are L, M, Q and H |  |
| PDX-BAR-110 | GiroCode: IBAN "…" is invalid | Length, country and check digits are verified. |
| PDX-BAR-111 | GiroCode: the name of the payee is missing or longer than 70 characters |  |
| PDX-BAR-112 | GiroCode: amount "…" is invalid, expected for example 1190.00 | Between 0.01 and 999999999.99 with a point as the separator. |
| PDX-BAR-113 | GiroCode: reference and remittance text exclude each other | The standard EPC069-12 allows only one of the two. |
| PDX-BAR-114 | GiroCode: the remittance text is longer than 140 characters |  |
| PDX-BAR-115 | GiroCode: the payload of … bytes is longer than 331 | Shorten name, reference or text. |

## Templates: package, schema, compiler and bindings (PDX-TPL)

| Code | Message | Explanation |
| --- | --- | --- |
| PDX-TPL-101 | XML not well-formed: … | template.xml is not XML. The position comes from the parser. |
| PDX-TPL-102 | the template has too many nodes |  |
| PDX-TPL-103 | element … does not belong to the namespace … | Declare the namespace with xmlns on the element template. |
| PDX-TPL-104 | the template is nested too deeply |  |
| PDX-TPL-105 | the element einvoice was removed in pdx 0.4.0, embed the data with attachments/attachment instead | pdx no longer creates e-invoices. An XML file can still be attached. |
| PDX-TPL-106 | attribute …:… is not allowed |  |
| PDX-TPL-107 | more than one root element |  |
| PDX-TPL-108 | … must not contain text |  |
| PDX-TPL-109 | the template is empty |  |
| PDX-TPL-110 | the root element must be template |  |
| PDX-TPL-111 | Schema: … | The template violates its schema template-v1.xsd, the violated rule follows. |
| PDX-TPL-112 | the template does not match the schema |  |
| PDX-TPL-201 | the template package is not a ZIP file: … |  |
| PDX-TPL-202 | the template package has more than … files |  |
| PDX-TPL-203 | … is larger than … MiB | Limit for a single file in the package. |
| PDX-TPL-204 | the unpacked template package is larger than … MiB | Limit for the whole package, protection against ZIP bombs. |
| PDX-TPL-205 | … is a duplicate in the package |  |
| PDX-TPL-206 | the directory is too large for a template package |  |
| PDX-TPL-207 | path "…" in the package is not allowed | Paths are relative, without .. and with / as the separator. |
| PDX-TPL-208 | file "…" does not belong in a template package, allowed are template.xml and the folders … | Move the file to one of the folders. |
| PDX-TPL-209 | template.xml is missing in the package |  |
| PDX-TPL-210 | … refers to "…", the file is missing in the package | Add the file or correct the reference. |
| PDX-TPL-211 | template.xml does not belong in the other files |  |
| PDX-TPL-301 | prefix … is reserved for the stylesheet | Choose another prefix in namespaces. |
| PDX-TPL-302 | size="custom" requires width and height |  |
| PDX-TPL-303 | a subform with layout="positioned" in the flow needs h | Positioned content has no natural height. |
| PDX-TPL-304 | element … is not supported by the compiler |  |
| PDX-TPL-305 | text with ref must not have content |  |
| PDX-TPL-306 | text resource "…" is missing for the language … | Add a string in resources for this language. |
| PDX-TPL-307 | unknown placeholder … in the pattern, allowed are {current} and {total} |  |
| PDX-TPL-308 | format pattern "…" requires formats in the template | Declare a locale with patterns in formats. |
| PDX-TPL-309 | format pattern "…" is missing in the locale … | Add the pattern to the locale of the language. |
| PDX-TPL-310 | "…" is not a style |  |
| PDX-TPL-311 | style "…" inherits from itself |  |
| PDX-TPL-312 | lengths "…" and "…" cannot be added | Both lengths need units that can be converted into each other. |
| PDX-TPL-313 | radio group without options: option elements or an enumeration in the data XSD are missing |  |
| PDX-TPL-314 | carryOver is only allowed in the table header |  |
| PDX-TPL-315 | subtotal is only allowed in the table footer |  |
| PDX-TPL-316 | format pattern "…" is not a number format |  |
| PDX-TPL-317 | next to carryOver a carry-over row may only contain text and field |  |
| PDX-TPL-318 | the XSLT could not be compiled |  |
| PDX-TPL-319 | data: … | The data cannot be processed, the cause follows. |
| PDX-TPL-320 | data …:…: … | The data is not well-formed XML. |
| PDX-TPL-381 | there is no token $… | Declare the token in tokens or correct the name. |
| PDX-TPL-382 | token $… refers to itself in a cycle |  |
| PDX-TPL-383 | token $… refers to $…, which is … |  |
| PDX-TPL-384 | font size $… is not a length token |  |
| PDX-TPL-385 | font refers to $…, which is not a font token |  |
| PDX-TPL-386 | font token … names no family |  |
| PDX-TPL-387 | … expects …, … is … |  |
| PDX-TPL-391 | XSLT | The generated stylesheet does not compile, usually because of an invalid XPath expression in the named element. |
| PDX-TPL-402 | dataRoot is missing and the data schema has … global elements | Set dataRoot on the element template. |
| PDX-TPL-403 | the prefix in dataRoot "…" is not declared in namespaces |  |
| PDX-TPL-404 | dataRoot … is not a global element of the data schema |  |
| PDX-TPL-405 | … is not a simple path, the input could not be written back to the data | Input fields need a path of element names and one attribute at most, without predicates and functions. |
| PDX-TPL-406 | … has neither option elements nor an enumeration in the data XSD, the field would have no choices |  |
| PDX-TPL-407 | option "…" is not in the enumeration of … (…) |  |
| PDX-TPL-408 | maxLength … is larger than the maximum length … of … in the data XSD, longer input only fails when it is extracted | Reduce maxLength or widen the data XSD. |
| PDX-TPL-409 | … has the type xs:…, onValue and offValue should match this type |  |
| PDX-TPL-410 | … can occur several times, but the subform does not repeat (repeat="true" is missing) | Set repeat="true" or bind a single node. |
| PDX-TPL-411 | … occurs at most once, the table then has only one row | Check whether the binding of the table is right. |
| PDX-TPL-412 | … can occur several times per data node, a total needs one value |  |
| PDX-TPL-413 | … has the type xs:…, only numbers can be totaled |  |
| PDX-TPL-414 | … has no text content, only numbers can be totaled |  |
| PDX-TPL-415 | … can occur several times, only tables and subforms with repeat="true" repeat | Bind a table or a repeating subform, or select one node with a predicate. |
| PDX-TPL-416 | … has no text content, only child elements |  |
| PDX-TPL-417 | number format … on … of type xs:… | Number formats need a numeric type. |
| PDX-TPL-418 | date format … on … of type xs:…, expected is xs:date |  |
| PDX-TPL-419 | format … on … of type xs:…, expected is xs:dateTime |  |
| PDX-TPL-420 | … leads beyond the root of the data |  |
| PDX-TPL-421 | the prefix in … is not declared in namespaces |  |
| PDX-TPL-422 | …: there is no … … under … | The data XSD does not know the name. Check the spelling and the prefix. |
| PDX-TPL-423 | data schema … is missing |  |
| PDX-TPL-424 | data schema …: … | The data XSD cannot be read, the cause follows. |
| PDX-TPL-425 | data schema …: … | The data XSD is invalid, the cause follows. |
| PDX-TPL-451 | the template names no data XSD (template/@schema), bindings are not checked | Add a data XSD, then pdx check finds wrong bindings. |
| PDX-TPL-452 | … …:… does not match …: … | The sample data violates the data XSD. |

## Data and form data (PDX-DATA)

| Code | Message | Explanation |
| --- | --- | --- |
| PDX-DATA-101 | font …: … |  |
| PDX-DATA-102 | data: … | The data cannot be processed, the cause follows. |
| PDX-DATA-103 | the template names no data XSD (template/@schema), strict validation is not possible | --strict needs a data XSD in the package. |
| PDX-DATA-104 | the data does not match …: … | The data violates the data XSD, the violated rules follow with line and column. |
| PDX-DATA-105 | … is not in the template package | Files of a template must be in its package. |
| PDX-DATA-121 | transformation | The template cannot process this data, for example because of a value that is not a number. |
| PDX-DATA-201 | the PDF contains no form fields | pdx reads forms that it created with a template. |
| PDX-DATA-202 | field …: TM "…" has an unknown structure | The PDF was not created by pdx or was changed by another program. |
| PDX-DATA-203 | field …: … |  |
| PDX-DATA-204 | neither embedded data nor template/@dataRoot, the data cannot be built | Give base data with --data or set dataRoot in the template. |
| PDX-DATA-205 | template element … is missing in the template | The PDF was created with another version of the template. |
| PDX-DATA-206 | … is not a form field |  |
| PDX-DATA-207 | the binding leads beyond the root of the data |  |
| PDX-DATA-208 | attribute … is not the last step of the binding |  |
| PDX-DATA-209 | step "…" is not a simple name |  |
| PDX-DATA-210 | prefix … is not declared in the template |  |
| PDX-DATA-211 | context path "…" is empty |  |
| PDX-DATA-212 | context path "…" does not match the root {…}… of the data |  |
| PDX-DATA-213 | context path "…" is not a path from fn:path |  |
| PDX-DATA-301 | the data is not well-formed XML: … |  |
| PDX-DATA-302 | the data has more than one root element |  |
| PDX-DATA-303 | the data has no root element |  |
| PDX-DATA-351 | XML with entity declarations (&lt;!ENTITY) is not processed, protection against entity expansion | Remove the DOCTYPE from the data. |

## Writing and reading PDF (PDX-PDF)

| Code | Message | Explanation |
| --- | --- | --- |
| PDX-PDF-101 | no catalog set |  |
| PDX-PDF-102 | object … is reserved but not filled |  |
| PDX-PDF-103 | PDF version "…" is not supported |  |
| PDX-PDF-151 | trailer without a valid Size |  |
| PDX-PDF-152 | trailer without Root |  |
| PDX-PDF-153 | object … is not a dictionary |  |
| PDX-PDF-154 | reference … … R with a generation above 0 is not supported |  |
| PDX-PDF-155 | an object of type … cannot be taken over |  |
| PDX-PDF-156 | object … is reserved but not filled |  |
| PDX-PDF-157 | the update contains no objects |  |
| PDX-PDF-201 | the color space CMYK is not supported for text and lines | Only images may use CMYK. Give colors as RGB. |
| PDX-PDF-202 | unknown area … |  |
| PDX-PDF-203 | page …: a glyph run uses the .notdef glyph | The font lacks a character, see PDX-FONT-190. |
| PDX-PDF-204 | font … is not declared in the document |  |
| PDX-PDF-205 | font … has no loadable font source |  |
| PDX-PDF-206 | font … was not embedded |  |
| PDX-PDF-207 | the font size must be positive |  |
| PDX-PDF-208 | field … has no area |  |
| PDX-PDF-209 | field …: … |  |
| PDX-PDF-210 | field …: unknown field type "…" |  |
| PDX-PDF-211 | field …: export value "…" is not allowed as a state |  |
| PDX-PDF-212 | image … is not declared in the document |  |
| PDX-PDF-213 | image … has no loadable image source |  |
| PDX-PDF-214 | image …: … |  |
| PDX-PDF-215 | CMYK images need an ICC profile |  |
| PDX-PDF-216 | image with alpha channel: … |  |
| PDX-PDF-217 | unknown image format |  |
| PDX-PDF-218 | link target "…" is missing |  |
| PDX-PDF-219 | link without a target |  |
| PDX-PDF-220 | the creation date is missing |  |
| PDX-PDF-221 | the document has no pages |  |
| PDX-PDF-222 | page …: … |  |
| PDX-PDF-224 | drawing with transparency: … |  |
| PDX-PDF-281 | XMP prefix "…" is invalid |  |
| PDX-PDF-282 | XMP prefix "…" is reserved for … |  |
| PDX-PDF-283 | XMP schema "…" without a namespace |  |
| PDX-PDF-284 | XMP property "…" is invalid |  |
| PDX-PDF-301 | not a PDF file | The file does not start with %PDF-. |
| PDX-PDF-302 | startxref is missing |  |
| PDX-PDF-303 | encrypted PDF files are not supported | Remove the encryption first. |
| PDX-PDF-304 | xref beyond the end of the file |  |
| PDX-PDF-305 | xref stream: … |  |
| PDX-PDF-306 | there is neither xref nor an xref stream at position … |  |
| PDX-PDF-307 | the trailer is not a dictionary |  |
| PDX-PDF-308 | xref table damaged |  |
| PDX-PDF-309 | xref table too short |  |
| PDX-PDF-310 | xref stream without a valid /W |  |
| PDX-PDF-311 | xref stream with an invalid /W |  |
| PDX-PDF-312 | xref stream too short |  |
| PDX-PDF-313 | object … refers to itself in a cycle |  |
| PDX-PDF-314 | object …: … |  |
| PDX-PDF-315 | object stream … is missing |  |
| PDX-PDF-316 | index … in object stream … is missing |  |
| PDX-PDF-317 | the decompressed stream is larger than … bytes | Protection against decompression bombs. |
| PDX-PDF-318 | filter … is not supported |  |
| PDX-PDF-319 | embedded file …: … |  |
| PDX-PDF-320 | unexpected > at position … |  |
| PDX-PDF-321 | unexpected character "…" at position … |  |
| PDX-PDF-322 | unexpected end of file |  |
| PDX-PDF-323 | nested deeper than … at position … |  |
| PDX-PDF-324 | key in the dictionary is not a name: … |  |
| PDX-PDF-325 | invalid number of columns … for the predictor |  |
| PDX-PDF-401 | page …: … |  |
| PDX-PDF-402 | page …: MCID … is a duplicate |  |
| PDX-PDF-403 | page …: … painting operators without marking | PDF/UA requires all content to be tagged or marked as an artifact. |
| PDX-PDF-404 | page …: … artifacts in content or content in artifacts |  |
| PDX-PDF-405 | page …: /StructParents is missing |  |
| PDX-PDF-406 | marked content without StructTreeRoot |  |
| PDX-PDF-407 | structure element … occurs several times |  |
| PDX-PDF-408 | … refers to page … MCID …, which does not exist |  |
| PDX-PDF-409 | page … MCID … belongs to several elements |  |
| PDX-PDF-410 | … without /StructParent |  |
| PDX-PDF-411 | ParentTree … does not point to the element of the … |  |
| PDX-PDF-412 | StructTreeRoot has more than one root element |  |
| PDX-PDF-413 | page … MCID … belongs to no element |  |
| PDX-PDF-414 | the ParentTree of page … has no entry for MCID … |  |
| PDX-PDF-415 | the ParentTree of page … points to another element for MCID … |  |

## Conformance: PDF/A and PDF/UA (PDX-CONF)

| Code | Message | Explanation |
| --- | --- | --- |
| PDX-CONF-101 | profile …: action … is forbidden, … only allows … |  |
| PDX-CONF-102 | profile …: named action … is forbidden, … only allows … |  |
| PDX-CONF-103 | profile …: ISO 19005-… 6.5.2 forbids additional actions (AA) on … |  |
| PDX-CONF-104 | profile …: ISO 19005-… 6.4.1 forbids additional actions (AA) on … |  |
| PDX-CONF-105 | profile …: triggers … in AA on … are forbidden, ISO 19005-4 6.6.3 only allows … |  |
| PDX-CONF-106 | profile …: ISO 19005-… 6.4.1 forbids actions (A) on form fields |  |
| PDX-CONF-107 | profile …: attachment "…" is not a PDF, … only allows attachments in … | Use a PDF/A-3 or PDF/A-4f profile for other attachments. |
| PDX-CONF-108 | profile …: attachment "…" is not a document in … (…) | Convert the attachment to PDF/A, or use a PDF/A-3 or PDF/A-4f profile. |
| PDX-CONF-109 | no profile given, available: … |  |
| PDX-CONF-110 | unknown profile "…", available: … |  |
| PDX-CONF-111 | profile "…" is given twice |  |
| PDX-CONF-112 | … requires PDF …, … requires PDF …, the two cannot be combined | PDF/UA-1 fits PDF/A-2 and PDF/A-3, PDF/UA-2 fits PDF/A-4. |
| PDX-CONF-113 | … stands for PDF without a conformance claim and cannot be combined |  |
| PDX-CONF-114 | only one PDF/A profile per file, given: … |  |
| PDX-CONF-115 | only one PDF/UA profile per file, given: … |  |
| PDX-CONF-151 | see explanation | The profile forbids a feature: "profile … forbids …", with the clause of the standard. |
| PDX-CONF-201 | the document title is missing (template/@title or fo:declarations), … requires dc:title | PDF/UA requires a title. Set title on the template or dc:title in fo:declarations. |
| PDX-CONF-202 | the document language is missing (template/@lang or xml:lang on fo:root), … | Screen readers need the language. Set lang on the template or xml:lang on fo:root. |
| PDX-CONF-203 | … without alternative text (alt or altBind), … | Describe the image with alt, or mark it as decoration. |
| PDX-CONF-204 | the first heading is … instead of H1, … | PDF/UA-1 requires headings to start with H1. |
| PDX-CONF-205 | heading … follows H…, level H… is missing, … | PDF/UA-1 forbids skipping heading levels. |
| PDX-CONF-206 | table without header cells (header section or scope on cells), … | Mark the header row or give the header cells a scope. |
| PDX-CONF-207 | form field without a label, … requires an accessible name | Set label on the field, screen readers announce it. |
| PDX-CONF-208 | link without text, … requires a description |  |
| PDX-CONF-209 | form field in header, footer or artifact, … requires a Form element in the structure tree |  |
| PDX-CONF-210 | link in header, footer or artifact, … requires every annotation in the structure tree |  |
| PDX-CONF-251 | profile …: ISO 19005-4 6.9 requires at least one file attachment for PDF/A-4f | Attach a file, or use the profile pdfa-4. |
| PDX-CONF-252 | file attachment without a name |  |
| PDX-CONF-253 | file attachment "…" is a duplicate |  |
| PDX-CONF-254 | file attachment "…": MIME type "…" is invalid |  |
| PDX-CONF-255 | file attachment "…": AFRelationship "…" is unknown | Allowed are Source, Data, Alternative, Supplement, Unspecified and, with PDF/A-4, also FormData, Schema and EncryptedPayload. |
| PDX-CONF-256 | file attachment "…": ISO 14289-2 8.14.1 requires a description |  |

## Signatures and time stamps (PDX-SIGN)

| Code | Message | Explanation |
| --- | --- | --- |
| PDX-SIGN-101 | hash algorithm … is not supported for RSA |  |
| PDX-SIGN-102 | hash algorithm … is not supported for ECDSA |  |
| PDX-SIGN-103 | key type … is not supported, expected RSA or ECDSA |  |
| PDX-SIGN-104 | hash algorithm … is not supported |  |
| PDX-SIGN-105 | the signer has no certificate |  |
| PDX-SIGN-106 | signing: … |  |
| PDX-SIGN-107 | the signing certificate is missing |  |
| PDX-SIGN-108 | the key does not match the signing certificate |  |
| PDX-SIGN-109 | unknown level "…", allowed are B-B, B-T, B-LT, B-LTA |  |
| PDX-SIGN-110 | level … needs a time stamp service (--tsa) | Give the address with --tsa. |
| PDX-SIGN-111 | certificate "…" expired on … |  |
| PDX-SIGN-112 | certificate "…" is only valid from … |  |
| PDX-SIGN-113 | signature field "…" is missing in the PDF |  |
| PDX-SIGN-114 | field "…" is not a signature field |  |
| PDX-SIGN-115 | signature field "…" is already signed |  |
| PDX-SIGN-116 | the PDF has no pages |  |
| PDX-SIGN-117 | placeholder of the signature not found |  |
| PDX-SIGN-118 | the placeholder for Contents does not have the expected length |  |
| PDX-SIGN-119 | the signature needs … bytes, … are reserved | The certificate chain is longer than expected. Raise the reserved size (PDFOptions.Reserve). |
| PDX-SIGN-120 | AcroForm has an unexpected type |  |
| PDX-SIGN-121 | time stamp service: … |  |
| PDX-SIGN-122 | issuer of "…" not found (AIA missing or not reachable) | B-LT and B-LTA embed the whole chain. Add the intermediate certificates to the key file. |
| PDX-SIGN-123 | certificate "…" was revoked on … |  |
| PDX-SIGN-124 | certificate "…" is revoked according to the CRL |  |
| PDX-SIGN-125 | neither OCSP nor CRL can be fetched for certificate "…" | B-LT and B-LTA embed the revocation status, the service of the issuer must be reachable. |
| PDX-SIGN-126 | … answers with … |  |
| PDX-SIGN-127 | PKCS#12 file not readable: … | Wrong password or damaged file, the cause follows. |
| PDX-SIGN-128 | the key in the PKCS#12 file cannot sign (…) |  |
| PDX-SIGN-129 | signing service …: only HTTPS is allowed | The token must not travel unencrypted. |
| PDX-SIGN-130 | signing service: certificate not readable: … |  |
| PDX-SIGN-131 | the signing service returns no certificate |  |
| PDX-SIGN-132 | signing service: the signature does not match the certificate |  |
| PDX-SIGN-133 | signing service: … |  |
| PDX-SIGN-134 | signing service … answers with … |  |
| PDX-SIGN-135 | signing service …: answer not readable |  |
| PDX-SIGN-136 | the time stamp service answers with … |  |
| PDX-SIGN-137 | time stamp: the imprint does not match the request |  |
| PDX-SIGN-138 | time stamp: the nonce does not match the request |  |
| PDX-SIGN-139 | time stamp: answer not readable |  |
| PDX-SIGN-140 | time stamp rejected, status … |  |
| PDX-SIGN-141 | time stamp: answer without a token |  |
| PDX-SIGN-142 | time stamp: … |  |
| PDX-SIGN-143 | time stamp: the content is not a TSTInfo |  |
| PDX-SIGN-144 | time stamp: TSTInfo not readable: … |  |
| PDX-SIGN-145 | CMS not readable: … |  |
| PDX-SIGN-146 | CMS contains no SignedData |  |
| PDX-SIGN-147 | SignedData not readable: … |  |
| PDX-SIGN-148 | content of SignedData not readable: … |  |
| PDX-SIGN-149 | certificates in SignedData: … |  |
| PDX-SIGN-150 | SignerInfo not readable: … |  |

## Validation with veraPDF (PDX-VERA)

| Code | Message | Explanation |
| --- | --- | --- |
| PDX-VERA-101 | mrr report: … |  |
| PDX-VERA-102 | there is no veraPDF validation for profile "…" |  |
| PDX-VERA-103 | no profile given | The PDF claims no conformance. Give the profile with --profile. |
| PDX-VERA-104 | veraPDF call failed: … … |  |
| PDX-VERA-105 | veraPDF report not readable: … … |  |
| PDX-VERA-106 | …=docker, but Docker is not installed |  |
| PDX-VERA-107 | no local veraPDF CLI of version … found | PDX_VERAPDF=local forbids Docker. Install the named version. |
| PDX-VERA-108 | veraPDF --version: … |  |
| PDX-VERA-109 | version of veraPDF not recognizable |  |
| PDX-VERA-151 | neither veraPDF … nor Docker found, installation: https://verapdf.org/software/ or Docker with the image … | pdx verify calls veraPDF, which is not part of pdx. |

## Server (PDX-SRV)

| Code | Message | Explanation |
| --- | --- | --- |
| PDX-SRV-101 | file name … occurs several times |  |
| PDX-SRV-102 | … is larger than … bytes |  |
| PDX-SRV-103 | the ZIP contains no XML file |  |
| PDX-SRV-104 | … records, at most … are allowed |  |
| PDX-SRV-105 | canceled: time limit or load | The record was not rendered. Split the batch or raise batchTimeout. |
| PDX-SRV-106 | … not readable: … |  |
| PDX-SRV-107 | address "…" is not an HTTP address |  |
| PDX-SRV-108 | address …: except for localhost only HTTPS is allowed | The API key must not travel unencrypted. |
| PDX-SRV-109 | pdx-server cannot be reached: … |  |
| PDX-SRV-110 | configuration …: … |  |
| PDX-SRV-111 | key "…": sha256 is not a SHA-256 hash in hex |  |
| PDX-SRV-112 | keys "…" and "…" have the same hash |  |
| PDX-SRV-113 | key …: the name is missing or a duplicate |  |
| PDX-SRV-114 | key "…": no rights |  |
| PDX-SRV-115 | key "…": unknown right "…", allowed are … |  |
| PDX-SRV-116 | maxBody and maxConcurrent must not be negative |  |
| PDX-SRV-117 | creationDate is not an RFC 3339 time |  |
| PDX-SRV-118 | not found |  |
| PDX-SRV-119 | template ID "…" is invalid |  |
| PDX-SRV-201 | Invalid parameters | The findings name the parameters. |
| PDX-SRV-202 | The body is not a ZIP |  |
| PDX-SRV-203 | Invalid batch | The findings name the entries. |
| PDX-SRV-204 | Busy | All slots for rendering are busy. Try again after Retry-After. |
| PDX-SRV-205 | Unknown path |  |
| PDX-SRV-206 | Store not available |  |
| PDX-SRV-207 | API key missing or unknown | Send the key as Authorization: Bearer or X-API-Key. |
| PDX-SRV-208 | Missing right | Extend rights of the key in the configuration. |
| PDX-SRV-209 | Request too large | Raise the limit in the configuration or reduce the body. |
| PDX-SRV-210 | Body not readable |  |
| PDX-SRV-211 | Unknown template or version |  |
| PDX-SRV-212 | Invalid template | The findings carry their own codes. |
| PDX-SRV-213 | Time limit exceeded |  |
| PDX-SRV-214 | Rendering failed | The findings carry their own codes. |
| PDX-SRV-215 | Invalid template ID |  |
| PDX-SRV-216 | Package too large |  |
| PDX-SRV-217 | The body must be {"version": "…"} |  |
| PDX-SRV-218 | veraPDF is not configured |  |
| PDX-SRV-219 | Invalid profile |  |
| PDX-SRV-220 | No temporary file possible |  |
| PDX-SRV-221 | veraPDF failed |  |
| PDX-SRV-222 | Signing is not configured |  |
| PDX-SRV-223 | Signing failed | The findings carry their own codes. |
| PDX-SRV-301 | PDX_SIGN_PASSWORD is missing for the signer |  |
| PDX-SRV-302 | signer "…": allowed are pkcs12:FILE and remote:URL |  |
| PDX-SRV-303 | expected a key of at least 16 characters on standard input |  |
| PDX-SRV-304 | -config or PDX_SERVER_CONFIG is missing |  |
| PDX-SRV-305 | templateDir is missing in the configuration |  |

## Designer (PDX-DES)

| Code | Message | Explanation |
| --- | --- | --- |
| PDX-DES-101 | file dialogs are not available here | The Designer runs in a browser (server mode). Enter the path instead. |
| PDX-DES-102 | the template has no data XSD | Load an XSD in the Data panel first. |
| PDX-DES-103 | data node … not found | The data XSD has changed. Drag the node again. |
| PDX-DES-104 | only simple values can be inserted into a text | Drop repeated nodes and groups on the canvas next to the text. |
| PDX-DES-105 | no template open |  |
| PDX-DES-106 | … has no text |  |
| PDX-DES-107 | … only takes text |  |
| PDX-DES-108 | … is not in this text | The field was moved or deleted in the meantime. |
| PDX-DES-109 | image … not readable: … | The image cannot be read, the cause follows. |
| PDX-DES-110 | unknown building block "…" |  |
| PDX-DES-111 | unknown backup "…" | The backup was already restored or discarded. |
| PDX-DES-112 | not connected to a pdx-server | Connect with address and API key in the Publish dialog. |
| PDX-DES-113 | the ID may only contain lowercase letters, digits, - and _, up to 64 characters |  |
| PDX-DES-114 | there is no sample data … |  |
| PDX-DES-115 | file … not found |  |
| PDX-DES-116 | unknown edge case "…" |  |
| PDX-DES-117 | the template has no data XSD yet |  |
| PDX-DES-118 | … is not under samples/ |  |
| PDX-DES-119 | XSD … not readable: … | The schema cannot be read, the cause follows. |
| PDX-DES-120 | Choose data root: … | The XSD declares several global elements. Choose the one the documents start with. |
| PDX-DES-121 | the template has no data XSD yet, load it directly | Replacing with a comparison needs an existing data XSD. |
| PDX-DES-122 | … takes no children |  |
| PDX-DES-123 | … does not belong in … | The template format does not allow this child here. |
| PDX-DES-124 | the template itself cannot be duplicated |  |
| PDX-DES-125 | it cannot be moved any further |  |
| PDX-DES-126 | the element is not in a table |  |
| PDX-DES-127 | a table needs at least one column |  |
| PDX-DES-128 | rows belong in the header, footer or rows of the table, not in … |  |
| PDX-DES-129 | unknown section "…" |  |
| PDX-DES-130 | the table already has a … |  |
| PDX-DES-131 | only cells can be merged |  |
| PDX-DES-132 | the following cell is wider than the gap | Reduce the span of the following cell first. |
| PDX-DES-133 | there are no cells to the right to merge |  |
| PDX-DES-134 | totals belong in cells |  |
| PDX-DES-135 | unknown total "…" |  |
| PDX-DES-136 | this column has no bound field that can be totaled | Totals need a field with a numeric type from the data XSD in the rows of the column. |
| PDX-DES-137 | unknown table command "…" |  |
| PDX-DES-138 | unknown token kind "…" |  |
| PDX-DES-139 | there is no token $… |  |
| PDX-DES-140 | "…" cannot be the name of a token | A name starts with a letter and contains letters, digits, hyphen, dot and underscore. |
| PDX-DES-141 | the name … is already taken |  |
| PDX-DES-142 | token $… is still used in … places | Remove the references with $name first. |
| PDX-DES-143 | unknown token command "…" |  |
| PDX-DES-144 | … is not a style |  |
| PDX-DES-145 | only release pages of pdx can be opened |  |
| PDX-DES-146 | presence: … | The condition refers to a node that the data XSD does not know. Such a condition is never met. |
| PDX-DES-147 | the template has no data root |  |
| PDX-DES-160 | veraPDF: … | veraPDF ended with an error, its message follows. |
| PDX-DES-162 | The PDF could not be created:… | The findings follow. The Problems panel leads to the elements. |
| PDX-DES-201 | nothing to undo |  |
| PDX-DES-202 | nothing to redo |  |
| PDX-DES-203 | … (reverting failed: …) | A change failed and could not be reverted. Save a copy and open the template again. |
| PDX-DES-204 | file "…" is not allowed in the package |  |
| PDX-DES-205 | setAttr without a name |  |
| PDX-DES-206 | … has no known type |  |
| PDX-DES-207 | … has no property … |  |
| PDX-DES-208 | the root cannot be removed |  |
| PDX-DES-209 | an element cannot be moved into itself |  |
| PDX-DES-210 | the root cannot be moved |  |
| PDX-DES-211 | unknown command "…" |  |
| PDX-DES-212 | content: … | The new content is not valid XML of the template format. |
| PDX-DES-213 | insert: … | The inserted part is not valid XML of the template format. |
| PDX-DES-214 | insert: no element |  |
| PDX-DES-215 | template … not found |  |
| PDX-DES-216 | the template has no location yet | Use Save as. |
| PDX-DES-217 | element "…" not found | The element was deleted or renamed in the meantime. |
| PDX-DES-218 | … is required |  |
| PDX-DES-219 | …: "…" is invalid, expected is … | The message names the expected form. |
| PDX-DES-251 | image data incomplete |  |
| PDX-DES-261 | data root … is not in the data XSD … | dataRoot must name a global element of the data XSD. |
| PDX-DES-262 | the template has no data root (dataRoot) |  |
