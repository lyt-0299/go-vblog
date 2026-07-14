import { http, unwrap } from './http.js'

let listController

export async function listDeployments(namespace, params = {}) {
  listController?.abort()
  listController = new AbortController()
  const path = `/kube/namespaces/${encodeURIComponent(namespace)}/deployments`
  return unwrap(await http.get(path, { params, signal: listController.signal }))
}

export function cancelDeploymentList() {
  listController?.abort()
  listController = undefined
}

export async function updateDeploymentImage(namespace, name, input) {
  const path = `/kube/namespaces/${encodeURIComponent(namespace)}/deployments/${encodeURIComponent(name)}/image`
  return unwrap(await http.patch(path, input))
}
