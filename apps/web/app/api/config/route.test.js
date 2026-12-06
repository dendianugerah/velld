import { afterEach, expect, test } from 'bun:test'
import { GET } from './route'

const original = {
  VELLD_API_URL: process.env.VELLD_API_URL,
  NEXT_PUBLIC_API_URL: process.env.NEXT_PUBLIC_API_URL,
}

function setEnv(key, value) {
  if (value === undefined) delete process.env[key]
  else process.env[key] = value
}

afterEach(() => {
  for (const [key, value] of Object.entries(original)) setEnv(key, value)
})

test.each([
  [' https://runtime.example.test ', 'https://legacy.example.test', 'https://runtime.example.test'],
  [undefined, 'https://legacy.example.test', 'https://legacy.example.test'],
  [' ', ' ', 'http://localhost:8080'],
  [undefined, undefined, 'http://localhost:8080'],
])('serves runtime URL %s or legacy URL %s, defaulting to localhost', async (runtime, legacy, expected) => {
  setEnv('VELLD_API_URL', runtime)
  setEnv('NEXT_PUBLIC_API_URL', legacy)
  const response = await GET()
  expect(response.status).toBe(200)
  expect(await response.json()).toEqual({ apiUrl: expected })
})
