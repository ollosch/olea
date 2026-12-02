export function getCardOverflowWarnings(content: readonly string[], availableCharacters: number): string[] {
  return content.some((part) => part.length > availableCharacters)
    ? ['Text may exceed the card. Use a larger format or edit the preferred text.']
    : []
}
