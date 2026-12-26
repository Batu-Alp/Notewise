// The server's errors are written for its log. This finds the text that tells
// the user what happened and what to do. The original stays available.
const KNOWN = [
  ['key', /ANTHROPIC_API_KEY|\.env\b/],
  ['limit', /monthly spending limit/],
  ['notMedia', /not a video or audio file/],
  ['silent', /has no sound|no speech found/],
  ['fileGone', /no longer (there|available)/],
  ['live', /live streams?|live event|premieres? in/i],
  ['unavailable', /\bprivate\b|video unavailable|not available|has been removed|members[- ]only|confirm your age/i],
  ['refused', /HTTP Error (403|429)|not a bot|rate.?limit/i],
  ['offline', /getaddrinfo|failed to resolve|name resolution|timed out|connection (refused|reset|aborted)|no such host|unreachable/i],
  ['memory', /out of memory|not enough GPU memory/i],
]

export function problemKey(job) {
  if (job.status === 'interrupted') return 'problem.interrupted'
  const known = KNOWN.find(([, pattern]) => pattern.test(job.error))
  return `problem.${known ? known[0] : 'other'}`
}
