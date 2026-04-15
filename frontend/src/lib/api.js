const BASE = '/api';

async function request(method, path, body) {
	const res = await fetch(BASE + path, {
		method,
		headers: body ? { 'Content-Type': 'application/json' } : {},
		body: body ? JSON.stringify(body) : undefined,
	});
	if (!res.ok) {
		const err = await res.json().catch(() => ({ error: res.statusText }));
		throw new Error(err.error || res.statusText);
	}
	if (res.status === 204) return null;
	return res.json();
}

export const api = {
	// Settings
	getSettings: () => request('GET', '/settings'),
	saveSettings: (s) => request('PUT', '/settings', s),

	// Projects
	listProjects: () => request('GET', '/projects'),
	createProject: (p) => request('POST', '/projects', p),
	getProject: (id) => request('GET', `/projects/${id}`),
	updateProject: (id, p) => request('PUT', `/projects/${id}`, p),
	deleteProject: (id) => request('DELETE', `/projects/${id}`),

	// Documents
	listDocuments: (projectId) => request('GET', `/projects/${projectId}/documents`),
	createDocument: (projectId, d) => request('POST', `/projects/${projectId}/documents`, d),
	getDocument: (id) => request('GET', `/documents/${id}`),
	updateDocument: (id, d) => request('PUT', `/documents/${id}`, d),
	deleteDocument: (id) => request('DELETE', `/documents/${id}`),

	// Drafts
	listDrafts: (docId) => request('GET', `/documents/${docId}/drafts`),
	createDraft: (docId, d) => request('POST', `/documents/${docId}/drafts`, d),
	getDraft: (id) => request('GET', `/drafts/${id}`),
	deleteDraft: (id) => request('DELETE', `/drafts/${id}`),

	// MCP Memory
	syncDocument: (documentId) => request('POST', '/mcp/sync', { document_id: documentId }),

	// Import / Export
	exportProject: (id) => BASE + `/projects/${id}/export`,
	importProject: async (file) => {
		const form = new FormData();
		form.append('file', file);
		const res = await fetch(BASE + '/projects/import', { method: 'POST', body: form });
		if (!res.ok) {
			const err = await res.json().catch(() => ({ error: res.statusText }));
			throw new Error(err.error || res.statusText);
		}
		return res.json();
	},
};

/**
 * Stream an SSE inference endpoint.
 * Calls onToken(string) for each token, returns a promise that resolves when done.
 */
export async function stream(endpoint, body, onToken, signal) {
	const res = await fetch(BASE + endpoint, {
		method: 'POST',
		headers: { 'Content-Type': 'application/json' },
		body: JSON.stringify(body),
		signal,
	});

	if (!res.ok) {
		const err = await res.json().catch(() => ({ error: res.statusText }));
		throw new Error(err.error || res.statusText);
	}

	const reader = res.body.getReader();
	const decoder = new TextDecoder();
	let buffer = '';

	while (true) {
		const { done, value } = await reader.read();
		if (done) break;

		buffer += decoder.decode(value, { stream: true });
		const lines = buffer.split('\n');
		buffer = lines.pop(); // keep incomplete line

		for (const line of lines) {
			if (!line.startsWith('data: ')) continue;
			const payload = line.slice(6).trim();
			if (payload === '[DONE]') return;
			try {
				const { token } = JSON.parse(payload);
				if (token) onToken(token);
			} catch {}
		}
	}
}
