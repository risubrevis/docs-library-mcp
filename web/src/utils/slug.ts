// Export-filename slug for libraries, matching the id convention in
// internal/parser/frontmatter.go (slugify: lowercase ASCII alphanumerics
// only, every other run collapsed to a single hyphen, no trailing/leading
// hyphens). Keeping the two in parity means hand-edited export filenames
// read the same as import-generated library ids.
export function slugify(value: string): string {
  return value
    .trim()
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
}
