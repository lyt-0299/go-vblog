import { getAccessToken, listBlogs, login, saveAccessToken } from './api.js'

const loginForm = document.querySelector('#login-form')
// 以下变量均是 index.html 中的 DOM 节点；事件处理器会读取输入、更新状态并渲染结果。
const filterForm = document.querySelector('#filter-form')
const loginButton = document.querySelector('#login-button')
const refreshButton = document.querySelector('#refresh-button')
const loginMessage = document.querySelector('#login-message')
const listMessage = document.querySelector('#list-message')
const sessionState = document.querySelector('#session-state')
const blogRows = document.querySelector('#blog-rows')

function setAuthenticated(authenticated) {
  sessionState.textContent = authenticated ? '已登录' : '未登录'
  sessionState.classList.toggle('active', authenticated)
  refreshButton.disabled = !authenticated
  filterForm.querySelector('button').disabled = !authenticated
}

function renderRows(items) {
  blogRows.replaceChildren()
  if (items.length === 0) {
    const row = document.createElement('tr')
    const cell = document.createElement('td')
    cell.colSpan = 5
    cell.textContent = '没有找到匹配博客'
    row.append(cell)
    blogRows.append(row)
    return
  }

  for (const item of items) {
    const row = document.createElement('tr')
    const values = [item.id, item.title, item.author_name || '-', item.status, new Date(item.updated_at).toLocaleString()]
    for (const value of values) {
      const cell = document.createElement('td')
      cell.textContent = String(value)
      row.append(cell)
    }
    blogRows.append(row)
  }
}

async function loadBlogs() {
  const data = new FormData(filterForm)
  listMessage.textContent = '正在加载...'
  try {
    const result = await listBlogs({
      keyword: String(data.get('keyword') || '').trim(),
      status: String(data.get('status') || ''),
    })
    renderRows(result.items || [])
    listMessage.textContent = '共 ' + result.total + ' 条，当前第 ' + result.page + ' 页'
  } catch (error) {
    const requestID = error.requestID ? '，request_id=' + error.requestID : ''
    listMessage.textContent = error.message + requestID
  }
}

loginForm.addEventListener('submit', async (event) => {
  event.preventDefault()
  const data = new FormData(loginForm)
  loginButton.disabled = true
  loginMessage.textContent = '正在登录...'
  try {
    const result = await login(String(data.get('username')), String(data.get('password')))
    saveAccessToken(result.access_token)
    setAuthenticated(true)
    loginMessage.textContent = '登录成功，access token 已保存到当前标签页。'
    await loadBlogs()
  } catch (error) {
    const requestID = error.requestID ? '，request_id=' + error.requestID : ''
    loginMessage.textContent = error.message + requestID
  } finally {
    loginButton.disabled = false
  }
})

filterForm.addEventListener('submit', (event) => {
  event.preventDefault()
  loadBlogs()
})

refreshButton.addEventListener('click', loadBlogs)
setAuthenticated(Boolean(getAccessToken()))
if (getAccessToken()) loadBlogs()
