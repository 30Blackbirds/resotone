/** How many characters a text has, as the API and Grundtone count them: an
 *  emoji is one (code points, not `length`). */
export const characters = (text: string): number => [...text].length
