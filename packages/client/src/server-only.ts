// What a bundler is given in the place of the client when it builds for a
// browser. It exports nothing, so the build stops at the import of createClient.
import { SERVER_ONLY } from './server-only-message.ts'

throw new Error(SERVER_ONLY)
