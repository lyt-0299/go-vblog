import http, { unwrap } from './http'
export async function createRelease(payload) { return unwrap(await http.post('/releases', payload)) }
export async function approveRelease(id, payload) { return unwrap(await http.post(`/releases/${id}/approve`, payload)) }
