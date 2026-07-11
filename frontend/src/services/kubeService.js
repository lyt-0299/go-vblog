import http, { unwrap } from './http'
export async function listPods(clusterId, namespace, params, signal) { return unwrap(await http.get(`/k8s/clusters/${clusterId}/namespaces/${namespace}/pods`, { params, signal })) }
export async function updateDeploymentImage(clusterId, namespace, name, payload) { return unwrap(await http.patch(`/k8s/clusters/${clusterId}/namespaces/${namespace}/deployments/${name}/image`, payload)) }
