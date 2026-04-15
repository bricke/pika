<script>
	import { onMount } from 'svelte';
	import { api, stream } from '$lib/api.js';

	// Layout state
	let panelExpanded = $state(true);
	let chatExpanded = $state(false);
	let view = $state('editor'); // 'editor' | 'settings'

	// Settings tab
	let settingsTab = $state('general'); // 'general' | 'models' | 'prompts' | 'memory'

	// Global settings
	let settings = $state({
		editor_endpoint: '',
		editor_model: '',
		editor_api_key: '',
		chat_endpoint: '',
		chat_model: '',
		chat_api_key: '',
		theme: 'light',
		storyline_context: 'medium',
		editor_system_prompt: '',
		complete_prompt: '',
		rewrite_prompt: '',
		expand_prompt: '',
		summarize_prompt: '',
		chat_system_prompt: '',
		storyline_system_prompt: '',
		storyline_complete_prompt: '',
		storyline_rewrite_prompt: '',
		storyline_expand_prompt: '',
		storyline_summarize_prompt: '',
		mcp_endpoint: '',
		mcp_api_key: '',
	});
	let settingsSaved = $state(false);

	// Project & documents
	let allProjects = $state([]);
	let project = $state(null);
	let projectName = $state('');
	let documents = $state([]);
	let currentDoc = $state(null);
	let saveTimer = null;

	// Project switcher menu
	let projectMenuOpen = $state(false);
	let projectMenuPos = $state({ x: 0, y: 0, width: 0 });
	let newProjectName = $state('');
	let creatingProject = $state(false);
	let newProjectInputEl = $state(null);

	$effect(() => {
		if (creatingProject && newProjectInputEl) newProjectInputEl.focus();
	});

	let chapters   = $derived(documents.filter(d => d.type === 'chapter').sort((a, b) => a.position - b.position));
	let characters = $derived(documents.filter(d => d.type === 'character').sort((a, b) => a.position - b.position));
	let storylines = $derived(documents.filter(d => d.type === 'storyline').sort((a, b) => a.position - b.position));

	// Editor
	let editorEl = $state(null);
	let completing = $state(false);

	// Floating toolbar
	let toolbar = $state({ visible: false, x: 0, y: 0 });
	let abortController = null;

	// Suggestion panel — savedRange kept outside $state to avoid Proxy wrapping DOM objects
	let suggestion = $state({
		visible: false,
		x: 0,
		y: 0,
		flip: false, // true = anchor to bottom (panel above selection)
		width: 0,
		maxTextHeight: 514, // capped by viewport on open
		text: '',
		streaming: false,
	});
	let savedRange = null;
	let suggestionTextEl = $state(null);

	// Drafts panel
	let rightPanelExpanded = $state(true);
	let drafts = $state([]);
	let creatingDraft = $state(false);
	let newDraftName = $state('');
	let newDraftNameInput = $state(null);

	$effect(() => {
		if (creatingDraft && newDraftNameInput) newDraftNameInput.focus();
	});

	$effect(() => {
		const id = currentDoc?.id;
		if (id) {
			api.listDrafts(id).then(d => { drafts = d; }).catch(() => {});
		} else {
			drafts = [];
		}
	});

	function formatDate(iso) {
		const d = new Date(iso);
		return d.toLocaleDateString(undefined, { month: 'short', day: 'numeric' }) +
			' ' + d.toLocaleTimeString(undefined, { hour: '2-digit', minute: '2-digit' });
	}

	async function saveDraft() {
		const title = newDraftName.trim();
		if (!currentDoc || !title) return;
		await saveCurrentDoc();
		const d = await api.createDraft(currentDoc.id, { title });
		drafts = [d, ...drafts];
		newDraftName = '';
		creatingDraft = false;
	}

	async function restoreDraft(draft) {
		if (!confirm(`Restore "${draft.title}"? Current content will be replaced.`)) return;
		const full = await api.getDraft(draft.id);
		if (editorEl) editorEl.innerText = full.content ?? '';
		await api.updateDocument(currentDoc.id, { ...currentDoc, content: full.content ?? '' }).catch(() => {});
	}

	async function deleteDraftItem(id) {
		if (!confirm('Delete this draft?')) return;
		await api.deleteDraft(id);
		drafts = drafts.filter(d => d.id !== id);
	}

	let syncingToMemory = $state(false);

	async function syncToMemory() {
		if (!currentDoc || syncingToMemory) return;
		await saveCurrentDoc();
		syncingToMemory = true;
		try {
			await Promise.all([
				api.syncDocument(currentDoc.id),
				new Promise(r => setTimeout(r, 600)),
			]);
		} catch (err) {
			if (!err.message.includes('document is empty')) {
				alert('Sync failed: ' + err.message);
			}
		} finally {
			syncingToMemory = false;
		}
	}

	// Chat
	let chatMessages = $state([]);
	let chatInput = $state('');
	let chatStreaming = $state(false);
	let chatMessagesEl = $state(null);
	let chatHeight = $state(320);

	function startChatResize(e) {
		e.preventDefault();
		const startY = e.clientY;
		const startHeight = chatHeight;
		const maxHeight = window.innerHeight * 0.8;

		function onMove(e) {
			const delta = startY - e.clientY;
			chatHeight = Math.max(120, Math.min(maxHeight, startHeight + delta));
		}
		function onUp() {
			window.removeEventListener('mousemove', onMove);
			window.removeEventListener('mouseup', onUp);
		}
		window.addEventListener('mousemove', onMove);
		window.addEventListener('mouseup', onUp);
	}

	onMount(async () => {
		const s = await api.getSettings().catch(() => null);
		if (s) Object.assign(settings, s);

		// Load or create default project
		let projects = await api.listProjects().catch(() => []);
		if (projects.length === 0) {
			const proj = await api.createProject({ name: 'My Project' });
			projects = [proj];
		}
		allProjects = projects;
		project = projects[0];
		projectName = projects[0].name;

		// Load documents and open first chapter
		const docs = await api.listDocuments(project.id).catch(() => []);
		documents = docs;

		const firstChapter = docs.find(d => d.type === 'chapter');
		if (firstChapter) await loadDocument(firstChapter);

		document.addEventListener('selectionchange', onSelectionChange);
		document.addEventListener('click', onClickOutside);
		return () => {
			document.removeEventListener('selectionchange', onSelectionChange);
			document.removeEventListener('click', onClickOutside);
		};
	});

	// --- Panel ---

	function togglePanel() { panelExpanded = !panelExpanded; }
	function toggleChat() { chatExpanded = !chatExpanded; }
	function openSettings() { view = 'settings'; rightPanelExpanded = false; }

	function onClickOutside(e) {
		if (!projectMenuOpen) return;
		if (!document.contains(e.target)) return; // target was removed by the click handler itself
		if (e.target.closest('.project-menu') || e.target.closest('.panel-title-btn')) return;
		projectMenuOpen = false;
		creatingProject = false;
		newProjectName = '';
	}

	function toggleProjectMenu(e) {
		if (projectMenuOpen) {
			projectMenuOpen = false;
			creatingProject = false;
			newProjectName = '';
			return;
		}
		const rect = e.currentTarget.getBoundingClientRect();
		projectMenuPos = { x: rect.left, y: rect.bottom + 4, width: Math.max(rect.width, 200) };
		projectMenuOpen = true;
	}

	async function switchProject(proj) {
		if (proj.id === project?.id) { projectMenuOpen = false; return; }
		await saveCurrentDoc();
		project = proj;
		projectName = proj.name;
		projectMenuOpen = false;
		creatingProject = false;
		const docs = await api.listDocuments(proj.id).catch(() => []);
		documents = docs;
		currentDoc = null;
		if (editorEl) editorEl.innerText = '';
		const first = docs.find(d => d.type === 'chapter');
		if (first) await loadDocument(first);
	}

	async function createProject() {
		const name = newProjectName.trim();
		if (!name) return;
		const proj = await api.createProject({ name });
		allProjects = [...allProjects, proj];
		newProjectName = '';
		creatingProject = false;
		await switchProject(proj);
	}

	async function deleteProject(id) {
		if (!confirm('Delete this project and all its documents? This cannot be undone.')) return;
		await api.deleteProject(id);
		allProjects = allProjects.filter(p => p.id !== id);
		if (project?.id === id) {
			if (allProjects.length === 0) {
				const proj = await api.createProject({ name: 'My Project' });
				allProjects = [proj];
			}
			await switchProject(allProjects[0]);
		}
	}

	async function exportProject(proj) {
		try {
			const res = await fetch(api.exportProject(proj.id));
			if (!res.ok) { alert('Export failed: HTTP ' + res.status); return; }
			const blob = await res.blob();
			const url = URL.createObjectURL(blob);
			const a = document.createElement('a');
			a.href = url;
			a.download = proj.name.replace(/\s+/g, '_') + '.zip';
			document.body.appendChild(a);
			a.click();
			document.body.removeChild(a);
			setTimeout(() => URL.revokeObjectURL(url), 1000);
		} catch (err) {
			alert('Export error: ' + err.message);
		}
	}

	let importFileInput = $state(null);

	function triggerImport() {
		importFileInput?.click();
	}

	async function handleImportFile(e) {
		const file = e.target.files?.[0];
		if (!file) return;
		e.target.value = '';
		try {
			const proj = await api.importProject(file);
			allProjects = [...allProjects, proj];
			projectMenuOpen = false;
			await switchProject(proj);
		} catch (err) {
			alert('Import failed: ' + err.message);
		}
	}

	// --- Settings ---

	async function saveSettings() {
		await Promise.all([
			api.saveSettings(settings),
			project && api.updateProject(project.id, { ...project, name: projectName }),
		]);
		if (project) { project = { ...project, name: projectName }; }
		settingsSaved = true;
		setTimeout(() => settingsSaved = false, 2000);
	}

	// --- Document management ---

	async function loadDocument(doc) {
		const full = await api.getDocument(doc.id);
		currentDoc = full;
		view = 'editor';
		if (editorEl) editorEl.innerText = full.content ?? '';
	}

	async function openDocument(doc) {
		await saveCurrentDoc();
		await loadDocument(doc);
	}

	async function saveCurrentDoc() {
		if (!currentDoc || !editorEl) return;
		clearTimeout(saveTimer);
		saveTimer = null;
		const content = editorEl.innerText;

		let title = currentDoc.title;
		if (currentDoc.type === 'character') {
			const firstLine = content.split('\n').find(l => l.trim());
			if (firstLine) title = firstLine.trim().slice(0, 80);
		}

		await api.updateDocument(currentDoc.id, { ...currentDoc, title, content }).catch(() => {});

		if (title !== currentDoc.title) {
			currentDoc = { ...currentDoc, title };
			documents = documents.map(d => d.id === currentDoc.id ? { ...d, title } : d);
		}
	}

	function handleEditorInput() {
		clearTimeout(saveTimer);
		saveTimer = setTimeout(saveCurrentDoc, 1500);
	}

	async function createDoc(type, title) {
		const doc = await api.createDocument(project.id, { type, title });
		documents = [...documents, doc];
		await openDocument(doc);
	}

	async function createChapter()   { await createDoc('chapter',   `Chapter ${chapters.length + 1}`); }
	async function createStoryline() { await createDoc('storyline', `Storyline ${storylines.length + 1}`); }
	async function createCharacter() { await createDoc('character', 'New Character'); }

	async function deleteDocument(id) {
		if (!confirm('Delete this document?')) return;
		await api.deleteDocument(id);
		documents = documents.filter(d => d.id !== id);
		if (currentDoc?.id === id) {
			const next = documents.find(d => d.type === 'chapter') ?? documents[0] ?? null;
			if (next) await loadDocument(next);
			else { currentDoc = null; if (editorEl) editorEl.innerText = ''; }
		}
	}

	// --- Editor keybinding ---

	function handleKeydown(e) {
		if (e.key === 'Enter' && e.ctrlKey) {
			e.preventDefault();
			triggerComplete();
		}
	}

	async function triggerComplete() {
		if (completing || !editorEl) return;
		completing = true;
		abortController = new AbortController();

		const docType = currentDoc?.type ?? 'chapter';
		const raw = getEditorContext();
		const { before, after } = windowContext(raw.before, raw.after, effectivePrompt('complete', docType));
		const range = getInsertionRange();

		try {
			await stream('/inference/complete', { project_id: project?.id ?? 0, doc_type: docType, before, after },
				(token) => insertToken(range, token),
				abortController.signal);
		} catch (e) {
			if (e.name !== 'AbortError') console.error(e);
		} finally {
			completing = false;
			abortController = null;
		}
	}

	// --- Floating toolbar ---

	function onSelectionChange() {
		if (suggestion.visible) return;
		const sel = window.getSelection();
		if (!sel || sel.isCollapsed || !editorEl?.contains(sel.anchorNode)) {
			toolbar.visible = false;
			return;
		}
		const rect = sel.getRangeAt(0).getBoundingClientRect();
		toolbar = {
			visible: true,
			x: rect.left + rect.width / 2,
			y: rect.top - 8,
		};
	}

	async function doAction(action) {
		if (suggestion.visible) return;
		const sel = window.getSelection();
		if (!sel || sel.isCollapsed) return;

		const selectionText = sel.toString();
		const docType = currentDoc?.type ?? 'chapter';
		const raw = getEditorContext();
		const { before, after } = windowContext(raw.before, raw.after, effectivePrompt(action, docType));
		const range = sel.getRangeAt(0);
		const selRect = range.getBoundingClientRect();
		const editorRect = editorEl.getBoundingClientRect();

		const spaceBelow = window.innerHeight - selRect.bottom;
		const flip = spaceBelow < 320;
		const y = flip
			? Math.min(window.innerHeight - selRect.top + 8, window.innerHeight - 320)
			: selRect.bottom + 8;

		// Max height for the text box: available viewport space minus overhead (actions bar + margins ~80px)
		const maxLines = 18 * 1.7 * 16 + 24; // 18 lines in px
		const available = window.innerHeight - y - 80;
		const maxTextHeight = Math.max(100, Math.min(maxLines, available));

		toolbar.visible = false;
		savedRange = range.cloneRange();
		suggestion = {
			visible: true,
			x: editorRect.left,
			y,
			flip,
			maxTextHeight,
			width: editorRect.width,
			text: '',
			streaming: true,
		};

		abortController = new AbortController();
		try {
			await stream('/inference/action', { project_id: project?.id ?? 0, doc_type: docType, action, selection: selectionText, before, after },
				(token) => {
				suggestion.text += token;
				suggestionTextEl?.scrollTo({ top: suggestionTextEl.scrollHeight });
			},
				abortController.signal);
		} catch (e) {
			if (e.name !== 'AbortError') console.error(e);
		} finally {
			suggestion.streaming = false;
			abortController = null;
		}
	}

	function acceptSuggestion() {
		if (!savedRange) return;
		savedRange.deleteContents();
		savedRange.insertNode(document.createTextNode(suggestion.text));
		savedRange.collapse(false);
		const sel = window.getSelection();
		sel.removeAllRanges();
		sel.addRange(savedRange);
		discardSuggestion();
	}

	function discardSuggestion() {
		abortController?.abort();
		savedRange = null;
		suggestion = { visible: false, x: 0, y: 0, flip: false, width: 0, maxTextHeight: 514, text: '', streaming: false };
	}

	function stopGeneration() {
		abortController?.abort();
	}

	// --- Chat ---

	// Resolves {{chapter_N}}, {{storyline_N}}, and {{character_name}} placeholders to document content.
	// The display text keeps the original placeholders; this returns the API-ready version.
	async function resolveDocRefs(text) {
		const pattern = /\{\{([^}]+)\}\}/g;
		const matches = [...text.matchAll(pattern)];
		if (matches.length === 0) return text;

		const sorted = {
			chapter:   [...chapters].sort((a, b) => a.position - b.position),
			storyline: [...storylines].sort((a, b) => a.position - b.position),
		};

		const slugify = (title) => title.toLowerCase().replace(/\s+/g, '_');

		let resolved = text;
		for (const [placeholder, ref] of matches) {
			let doc = null;
			let label = '';

			const numMatch = ref.match(/^(chapter|storyline)_(\d+)$/);
			const charMatch = ref.match(/^character_(.+)$/);

			if (numMatch) {
				const [, type, numStr] = numMatch;
				const idx = parseInt(numStr, 10) - 1;
				doc = sorted[type]?.[idx];
				if (doc) label = `[${type === 'chapter' ? 'Chapter' : 'Storyline'} ${parseInt(numStr, 10)} — "${doc.title}"]`;
			} else if (charMatch) {
				const slug = charMatch[1];
				doc = characters.find(c => slugify(c.title) === slug);
				if (doc) label = `[Character — "${doc.title}"]`;
			}

			if (!doc) continue;
			try {
				const full = await api.getDocument(doc.id);
				resolved = resolved.replace(placeholder, `${label}\n\n${full.content}`);
			} catch {}
		}
		return resolved;
	}

	async function sendChat() {
		const text = chatInput.trim();
		if (!text || chatStreaming) return;

		chatMessages = [...chatMessages, { role: 'user', content: text }];
		chatInput = '';
		chatStreaming = true;

		const assistantIdx = chatMessages.length;
		chatMessages = [...chatMessages, { role: 'assistant', content: '' }];

		// Resolve doc refs in the last user message before sending to the API
		const resolvedText = await resolveDocRefs(text);
		const apiMessages = chatMessages.slice(0, assistantIdx).map((m, i) =>
			i === assistantIdx - 1 ? { ...m, content: resolvedText } : m
		);

		let content = '';
		abortController = new AbortController();
		try {
			await stream('/inference/chat',
				{ project_id: project?.id ?? 0, messages: apiMessages },
				(token) => {
					content += token;
					chatMessages = chatMessages.map((m, i) =>
						i === assistantIdx ? { ...m, content } : m
					);
					chatMessagesEl?.scrollTo({ top: chatMessagesEl.scrollHeight });
				},
				abortController.signal);
		} catch (e) {
			if (e.name !== 'AbortError') console.error(e);
		} finally {
			chatStreaming = false;
			abortController = null;
		}
	}

	function handleChatKeydown(e) {
		if (e.key === 'Enter' && !e.shiftKey) {
			e.preventDefault();
			sendChat();
		}
	}

	// --- Helpers ---

	// Returns the effective prompt template for a given action and doc type,
	// mirroring the backend's pickPrompt fallback logic.
	function effectivePrompt(action, docType) {
		const base = settings[`${action}_prompt`] ?? '';
		const sl   = settings[`storyline_${action}_prompt`] ?? '';
		return docType === 'storyline' ? (sl || base) : base;
	}

	// Truncates before/after to the configured word limit.
	// If the template only uses {{before}}, the full limit goes to before (and vice versa).
	// If both are used (or no template), the limit is split evenly.
	function windowContext(before, after, template) {
		const limits = { small: 1000, medium: 2000, large: 4000 };
		const limit = limits[settings.storyline_context];
		if (!limit) return { before, after }; // "full" — no truncation

		const hasBefore = template.includes('{{before}}');
		const hasAfter  = template.includes('{{after}}');

		if (hasBefore && !hasAfter) return { before: lastWords(before, limit), after };
		if (hasAfter  && !hasBefore) return { before, after: firstWords(after, limit) };
		const half = Math.floor(limit / 2);
		return { before: lastWords(before, half), after: firstWords(after, half) };
	}

	function lastWords(text, n) {
		const words = text.trim().split(/\s+/);
		return words.length <= n ? text : words.slice(-n).join(' ');
	}

	function firstWords(text, n) {
		const words = text.trim().split(/\s+/);
		return words.length <= n ? text : words.slice(0, n).join(' ');
	}

	function getEditorContext() {
		const sel = window.getSelection();
		if (!sel?.rangeCount || !editorEl) return { before: '', after: '' };
		const range = sel.getRangeAt(0);

		const pre = document.createRange();
		pre.selectNodeContents(editorEl);
		pre.setEnd(range.startContainer, range.startOffset);

		const post = document.createRange();
		post.selectNodeContents(editorEl);
		post.setStart(range.endContainer, range.endOffset);

		return { before: pre.toString(), after: post.toString() };
	}

	function getInsertionRange() {
		const sel = window.getSelection();
		if (!sel?.rangeCount) return null;
		const range = sel.getRangeAt(0).cloneRange();
		range.collapse(true);
		return range;
	}

	function insertToken(range, token) {
		if (!range) return;
		const node = document.createTextNode(token);
		range.insertNode(node);
		range.setStartAfter(node);
		range.setEndAfter(node);
		const sel = window.getSelection();
		sel.removeAllRanges();
		sel.addRange(range);
	}
</script>

{#snippet iconCollapse()}
<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
	<polyline points="9 18 15 12 9 6"/>
</svg>
{/snippet}

{#snippet iconExpand()}
<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
	<polyline points="15 18 9 12 15 6"/>
</svg>
{/snippet}

{#snippet iconChat()}
<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
	<path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z"/>
</svg>
{/snippet}

<!-- Floating toolbar (fixed, appears above selection) -->
{#if toolbar.visible}
	<div class="toolbar" style="left: {toolbar.x}px; top: {toolbar.y}px">
		<button class="toolbar-btn" onclick={() => doAction('rewrite')}>Rewrite</button>
		<button class="toolbar-btn" onclick={() => doAction('expand')}>Expand</button>
		<button class="toolbar-btn" onclick={() => doAction('summarize')}>Summarize</button>
	</div>
{/if}

<!-- Suggestion panel (fixed, appears below or above selection) -->
{#if suggestion.visible}
	<div class="suggestion" style="left: {suggestion.x}px; {suggestion.flip ? `bottom: ${suggestion.y}px` : `top: ${suggestion.y}px`}; width: {suggestion.width}px">
		<div class="suggestion-text" bind:this={suggestionTextEl} style="max-height: {suggestion.maxTextHeight}px">
			{#if suggestion.streaming && suggestion.text === ''}
				<span class="thinking"><span></span><span></span><span></span></span>
			{:else}
				{suggestion.text}{#if suggestion.streaming}<span class="suggestion-cursor">▍</span>{/if}
			{/if}
		</div>
		<div class="suggestion-actions">
			<button class="suggestion-btn suggestion-btn--accept" onclick={acceptSuggestion} disabled={suggestion.streaming}>
				Accept
			</button>
			<button class="suggestion-btn suggestion-btn--discard" onclick={discardSuggestion}>
				Discard
			</button>
		</div>
	</div>
{/if}

<!-- Hidden file input for project import -->
<input type="file" accept=".zip" style="display:none" bind:this={importFileInput} onchange={handleImportFile} />

<!-- Project switcher menu -->
{#if projectMenuOpen}
	<div class="project-menu" style="left: {projectMenuPos.x}px; top: {projectMenuPos.y}px; min-width: {projectMenuPos.width}px">
		{#each allProjects as p (p.id)}
			<div class="project-menu-row">
				<div class="project-menu-item" class:active={p.id === project?.id} onclick={() => switchProject(p)}>
					<span class="project-menu-name">{p.name}</span>
				</div>
				<button class="project-menu-action" title="Export project" onclick={() => exportProject(p)}>↓</button>
				<button class="project-menu-delete" title="Delete project" onclick={() => deleteProject(p.id)}>×</button>
			</div>
		{/each}
		<div class="project-menu-divider"></div>
		{#if creatingProject}
			<div class="project-menu-create">
				<input
					class="project-menu-input"
					type="text"
					placeholder="Project name"
					bind:value={newProjectName}
					bind:this={newProjectInputEl}
					onkeydown={(e) => { if (e.key === 'Enter') createProject(); if (e.key === 'Escape') { creatingProject = false; newProjectName = ''; } }}
				/>
				<button class="project-menu-create-btn" onclick={createProject}>Create</button>
			</div>
		{:else}
			<div class="project-menu-item project-menu-item--new" onclick={() => creatingProject = true}>
				+ New project
			</div>
			<div class="project-menu-item project-menu-item--new" onclick={triggerImport}>
				↑ Import project
			</div>
		{/if}
	</div>
{/if}

<!-- Generating indicator (continuation only) -->
{#if completing}
	<div class="generating">
		<span>Generating…</span>
		<button onclick={stopGeneration}>Stop</button>
	</div>
{/if}

<div class="app">
	<div
		class="workspace"
		style="bottom: {chatExpanded ? `${chatHeight}px` : 'var(--chat-bar-height)'}"
	>
		<!-- Left panel -->
		<aside class="left-panel" class:expanded={panelExpanded}>
			{#if panelExpanded}
				<div class="panel-content">
					<div class="panel-header">
						<button class="panel-title-btn" onclick={toggleProjectMenu}>
							<span class="panel-title-name">{project?.name ?? '…'}</span>
							<svg width="10" height="10" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" stroke-linecap="round" stroke-linejoin="round" style="flex-shrink:0;opacity:0.5">
								<polyline points="6 9 12 15 18 9"/>
							</svg>
						</button>
						<button class="panel-toggle" onclick={togglePanel} title="Collapse panel">
							{@render iconCollapse()}
						</button>
					</div>

					<div class="panel-section">
						<div class="panel-section-header">
							<span>Storyline</span>
							<button class="btn-icon" title="New storyline" onclick={createStoryline}>+</button>
						</div>
						{#if storylines.length === 0}
							<p class="panel-empty">No storylines yet</p>
						{:else}
							<ul class="nav-list">
								{#each storylines as s, i (s.id)}
									<li
										class="nav-item nav-item--deletable"
										class:active={currentDoc?.id === s.id}
										onclick={() => openDocument(s)}
									>
										<span class="nav-item-num">{i + 1}</span>
										<span class="nav-item-label">{s.title}</span>
										<button
											class="nav-item-delete"
											title="Delete"
											onclick={(e) => { e.stopPropagation(); deleteDocument(s.id); }}
										>×</button>
									</li>
								{/each}
							</ul>
						{/if}
					</div>

					<div class="panel-section panel-section--grow">
						<div class="panel-section-header">
							<span>Chapters</span>
							<button class="btn-icon" title="New chapter" onclick={createChapter}>+</button>
						</div>
						<ul class="nav-list nav-list--scroll">
							{#each chapters as ch, i (ch.id)}
								<li
									class="nav-item nav-item--deletable"
									class:active={currentDoc?.id === ch.id}
									onclick={() => openDocument(ch)}
								>
									<span class="nav-item-num">{i + 1}</span>
									<span class="nav-item-label">{ch.title}</span>
									<button
										class="nav-item-delete"
										title="Delete"
										onclick={(e) => { e.stopPropagation(); deleteDocument(ch.id); }}
									>×</button>
								</li>
							{/each}
							{#if chapters.length === 0}
								<li class="panel-empty">No chapters yet</li>
							{/if}
						</ul>
					</div>

					<div class="panel-section">
						<div class="panel-section-header">
							<span>Characters</span>
							<button class="btn-icon" title="New character" onclick={createCharacter}>+</button>
						</div>
						{#if characters.length === 0}
							<p class="panel-empty">No characters yet</p>
						{:else}
							<ul class="nav-list">
								{#each characters as ch (ch.id)}
									<li
										class="nav-item nav-item--deletable"
										class:active={currentDoc?.id === ch.id}
										onclick={() => openDocument(ch)}
									>
										<span class="nav-item-label">{ch.title}</span>
										<button
											class="nav-item-delete"
											title="Delete"
											onclick={(e) => { e.stopPropagation(); deleteDocument(ch.id); }}
										>×</button>
									</li>
								{/each}
							</ul>
						{/if}
					</div>

					<div class="panel-section panel-section--bottom">
						<div class="panel-section-header"><span>Settings</span></div>
						<ul class="nav-list">
							<li class="nav-item" class:active={view === 'settings'} onclick={openSettings}>
								Global Settings
							</li>
						</ul>
					</div>
				</div>
			{:else}
				<button class="panel-toggle panel-toggle--collapsed" onclick={togglePanel} title="Expand panel">
					{@render iconExpand()}
				</button>
			{/if}
		</aside>

		<!-- Main area -->
		<div class="editor-area">
			<!-- Editor: always in DOM so content persists when switching to settings -->
			<div
				class="editor"
				style="display: {view === 'editor' ? '' : 'none'}"
				contenteditable="true"
				spellcheck="true"
				data-placeholder="Start writing… (Ctrl+Enter to continue)"
				bind:this={editorEl}
				onkeydown={handleKeydown}
				oninput={handleEditorInput}
			></div>

			{#if view === 'settings'}
				<div class="settings">
					<div class="settings-header">
						<h2 class="settings-title">Global Settings</h2>
						<button class="settings-close" onclick={() => view = 'editor'} title="Back to editor">
							<svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
								<line x1="18" y1="6" x2="6" y2="18"/><line x1="6" y1="6" x2="18" y2="18"/>
							</svg>
						</button>
					</div>

					<div class="settings-tabs">
						<button class="settings-tab" class:active={settingsTab === 'general'}  onclick={() => settingsTab = 'general'}>General</button>
						<button class="settings-tab" class:active={settingsTab === 'models'}   onclick={() => settingsTab = 'models'}>Models</button>
						<button class="settings-tab" class:active={settingsTab === 'prompts'}  onclick={() => settingsTab = 'prompts'}>Prompts</button>
						<button class="settings-tab" class:active={settingsTab === 'memory'}   onclick={() => settingsTab = 'memory'}>Memory</button>
					</div>

					{#if settingsTab === 'general'}
						<div class="settings-group">
							<label class="settings-label" for="project-name">Project name</label>
							<input id="project-name" class="settings-input" type="text" bind:value={projectName} />
						</div>

						<div class="settings-group">
							<label class="settings-label" for="context-size">Storyline context</label>
							<select id="context-size" class="settings-input settings-select" bind:value={settings.storyline_context}>
								<option value="small">Small — 1k tokens</option>
								<option value="medium">Medium — 2k tokens</option>
								<option value="large">Large — 4k tokens</option>
								<option value="full">Full document</option>
							</select>
						</div>

						<div class="settings-group">
							<label class="settings-label" for="theme">Theme</label>
							<select id="theme" class="settings-input settings-select" bind:value={settings.theme}>
								<option value="light">Light</option>
								<option value="dark">Dark</option>
							</select>
						</div>
					{/if}

					{#if settingsTab === 'models'}
						<div class="settings-group">
							<div class="settings-label settings-label--section">Editor model</div>
							<div class="settings-subgroup">
								<input class="settings-input" type="text" placeholder="Endpoint URL" bind:value={settings.editor_endpoint} />
								<input class="settings-input" type="text" placeholder="Model name" bind:value={settings.editor_model} />
								<input class="settings-input" type="password" placeholder="API key (optional)" bind:value={settings.editor_api_key} />
							</div>
						</div>

						<div class="settings-group">
							<div class="settings-label settings-label--section">Chat model</div>
							<div class="settings-subgroup">
								<input class="settings-input" type="text" placeholder="Endpoint URL" bind:value={settings.chat_endpoint} />
								<input class="settings-input" type="text" placeholder="Model name" bind:value={settings.chat_model} />
								<input class="settings-input" type="password" placeholder="API key (optional)" bind:value={settings.chat_api_key} />
							</div>
						</div>
					{/if}

					{#if settingsTab === 'prompts'}
						<div class="settings-group">
							<div class="settings-label settings-label--section">Chapter prompts</div>
							<p class="settings-hint">
								Leave a field empty to use the built-in default. Use <code>&#123;&#123;variable&#125;&#125;</code> placeholders to control exactly where text is inserted. If any placeholder is present, only your template is sent — nothing is appended automatically.
								<br/><strong>Continue:</strong> <code>&#123;&#123;before&#125;&#125;</code> <code>&#123;&#123;after&#125;&#125;</code> &nbsp;
								<strong>Actions:</strong> <code>&#123;&#123;selection&#125;&#125;</code> <code>&#123;&#123;before&#125;&#125;</code> <code>&#123;&#123;after&#125;&#125;</code>
							</p>
							<div class="settings-subgroup">
								<label class="settings-label" for="p-editor-system">System prompt</label>
								<textarea id="p-editor-system" class="settings-input settings-textarea" placeholder="You are a creative writing assistant. Continue the text naturally…" bind:value={settings.editor_system_prompt}></textarea>
								<label class="settings-label" for="p-continue">Continue</label>
								<textarea id="p-continue" class="settings-input settings-textarea" placeholder="Continue from exactly where this text ends:" bind:value={settings.complete_prompt}></textarea>
								<label class="settings-label" for="p-rewrite">Rewrite</label>
								<textarea id="p-rewrite" class="settings-input settings-textarea" placeholder="Rewrite the following passage, improving clarity and flow…" bind:value={settings.rewrite_prompt}></textarea>
								<label class="settings-label" for="p-expand">Expand</label>
								<textarea id="p-expand" class="settings-input settings-textarea" placeholder="Expand the following passage with more detail…" bind:value={settings.expand_prompt}></textarea>
								<label class="settings-label" for="p-summarize">Summarize</label>
								<textarea id="p-summarize" class="settings-input settings-textarea" placeholder="Summarize the following passage concisely…" bind:value={settings.summarize_prompt}></textarea>
							</div>
						</div>

						<div class="settings-group">
							<div class="settings-label settings-label--section">Storyline prompts</div>
							<p class="settings-hint">Falls back to chapter prompts if left empty.</p>
							<div class="settings-subgroup">
								<label class="settings-label" for="p-sl-system">System prompt</label>
								<textarea id="p-sl-system" class="settings-input settings-textarea" placeholder="You are a creative writing assistant helping plan a story outline…" bind:value={settings.storyline_system_prompt}></textarea>
								<label class="settings-label" for="p-sl-continue">Continue</label>
								<textarea id="p-sl-continue" class="settings-input settings-textarea" placeholder="Continue from exactly where this storyline ends:" bind:value={settings.storyline_complete_prompt}></textarea>
								<label class="settings-label" for="p-sl-rewrite">Rewrite</label>
								<textarea id="p-sl-rewrite" class="settings-input settings-textarea" placeholder="Rewrite the following storyline passage…" bind:value={settings.storyline_rewrite_prompt}></textarea>
								<label class="settings-label" for="p-sl-expand">Expand</label>
								<textarea id="p-sl-expand" class="settings-input settings-textarea" placeholder="Expand the following storyline beat with more detail…" bind:value={settings.storyline_expand_prompt}></textarea>
								<label class="settings-label" for="p-sl-summarize">Summarize</label>
								<textarea id="p-sl-summarize" class="settings-input settings-textarea" placeholder="Summarize the following storyline section concisely…" bind:value={settings.storyline_summarize_prompt}></textarea>
							</div>
						</div>

						<div class="settings-group">
							<div class="settings-label settings-label--section">Chat prompts</div>
							<div class="settings-subgroup">
								<label class="settings-label" for="p-chat-system">System prompt</label>
								<textarea id="p-chat-system" class="settings-input settings-textarea" placeholder="You are a helpful research assistant." bind:value={settings.chat_system_prompt}></textarea>
							</div>
						</div>
					{/if}

					{#if settingsTab === 'memory'}
						<div class="settings-group">
							<div class="settings-label settings-label--section">Mnem-O-Matic</div>
							<p class="settings-hint">Connect a Mnem-O-Matic MCP server to sync documents to memory. Documents are stored under a namespace derived from the project name. Leave empty to disable.</p>
							<div class="settings-subgroup">
								<input class="settings-input" type="text" placeholder="MCP server URL (e.g. https://host/mcp)" bind:value={settings.mcp_endpoint} />
							<input class="settings-input" type="password" placeholder="Bearer token" bind:value={settings.mcp_api_key} />
							</div>
						</div>
					{/if}

					<div class="settings-actions">
						<button class="btn-save" onclick={saveSettings}>
							{settingsSaved ? 'Saved' : 'Save'}
						</button>
					</div>
				</div>
			{/if}
		</div>

		<!-- Right panel (drafts) -->
		<div class="right-panel-outer">
		{#if currentDoc && settings.mcp_endpoint}
			<button
				class="sync-memory-btn"
				class:syncing={syncingToMemory}
				onclick={syncToMemory}
				title={syncingToMemory ? 'Syncing…' : 'Sync to memory'}
				disabled={syncingToMemory}
			>
				<svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
					<polyline points="1 4 1 10 7 10"/>
					<polyline points="23 20 23 14 17 14"/>
					<path d="M20.49 9A9 9 0 0 0 5.64 5.64L1 10M23 14l-4.64 4.36A9 9 0 0 1 3.51 15"/>
				</svg>
			</button>
		{/if}
		<aside class="right-panel" class:expanded={rightPanelExpanded}>
			{#if rightPanelExpanded}
				<div class="panel-content">
					<div class="panel-header">
						<span class="panel-title-name">Drafts</span>
						<div style="display:flex;gap:4px;align-items:center">
							{#if currentDoc}
								<button class="btn-icon" title="Save draft" onclick={() => { creatingDraft = true; }}>+</button>
							{/if}
							<button class="panel-toggle" onclick={() => rightPanelExpanded = false} title="Collapse panel">
								{@render iconExpand()}
							</button>
						</div>
					</div>

					{#if creatingDraft}
						<div class="draft-create">
							<input
								class="draft-name-input"
								type="text"
								placeholder="Draft name"
								bind:value={newDraftName}
								bind:this={newDraftNameInput}
								onkeydown={(e) => { if (e.key === 'Enter') saveDraft(); if (e.key === 'Escape') { creatingDraft = false; newDraftName = ''; } }}
							/>
							<button class="draft-create-btn" onclick={saveDraft}>Save</button>
						</div>
					{/if}

					{#if !currentDoc}
						<p class="panel-empty">Open a document to manage drafts.</p>
					{:else if drafts.length === 0}
						<p class="panel-empty">No drafts yet. Hit + to save one.</p>
					{:else}
						<ul class="draft-list">
							{#each drafts as d (d.id)}
								<li class="draft-item">
									<div class="draft-item-info">
										<span class="draft-item-title">{d.title}</span>
										<span class="draft-item-date">{formatDate(d.created_at)}</span>
									</div>
									<div class="draft-item-actions">
										<button class="draft-action-btn" onclick={() => restoreDraft(d)}>Restore</button>
										<button class="draft-action-btn draft-action-btn--delete" onclick={() => deleteDraftItem(d.id)}>×</button>
									</div>
								</li>
							{/each}
						</ul>
					{/if}
				</div>
			{:else}
				<button class="panel-toggle panel-toggle--collapsed" onclick={() => rightPanelExpanded = true} title="Show drafts">
					{@render iconCollapse()}
				</button>
			{/if}
		</aside>
		</div>
	</div>

	<!-- Bottom chat panel -->
	<div class="chat-panel" class:expanded={chatExpanded} style={chatExpanded ? `height: ${chatHeight}px` : ''}>
		{#if chatExpanded}
			<div class="chat-resize-handle" onmousedown={startChatResize}></div>
		{/if}
		<button class="chat-bar" onclick={toggleChat}>
			<span class="chat-bar-icon">{@render iconChat()}</span>
			<span class="chat-bar-label">Research</span>
			<span class="chat-bar-chevron" style="transform: rotate({chatExpanded ? '0deg' : '180deg'})">
				<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
					<polyline points="18 15 12 9 6 15"/>
				</svg>
			</span>
		</button>

		{#if chatExpanded}
			<div class="chat-content">
				<div class="chat-messages" bind:this={chatMessagesEl}>
					{#if chatMessages.length === 0}
						<p class="chat-empty">Ask anything — this conversation won't affect your document.</p>
					{:else}
						{#each chatMessages as msg, i}
							<div class="chat-msg chat-msg--{msg.role}">
								<span class="chat-msg-role">{msg.role === 'user' ? 'You' : 'AI'}</span>
								{#if chatStreaming && msg.role === 'assistant' && i === chatMessages.length - 1 && msg.content === ''}
									<p class="chat-msg-content"><span class="thinking"><span></span><span></span><span></span></span></p>
								{:else}
									<p class="chat-msg-content">{msg.content}{#if chatStreaming && msg.role === 'assistant' && i === chatMessages.length - 1}<span class="suggestion-cursor">▍</span>{/if}</p>
								{/if}
							</div>
						{/each}
					{/if}
				</div>
				<div class="chat-input-row">
					<input
						class="chat-input"
						type="text"
						placeholder={"Ask something… use {{chapter_1}}, {{storyline_1}}, or {{character_gandalf}} to inject a document"}
						bind:value={chatInput}
						onkeydown={handleChatKeydown}
						disabled={chatStreaming}
					/>
					<button class="chat-send" onclick={sendChat} disabled={chatStreaming}>
						{chatStreaming ? '…' : 'Send'}
					</button>
				</div>
			</div>
		{/if}
	</div>
</div>

<style>
	.app {
		height: 100vh;
		display: flex;
		flex-direction: column;
		position: relative;
	}

	/* Workspace */
	.workspace {
		position: absolute;
		top: 0;
		left: 0;
		right: 0;
		display: flex;
		flex-direction: row;
		transition: bottom 0.2s ease;
		overflow: hidden;
	}

	/* Editor */
	.editor-area {
		flex: 1;
		overflow-y: auto;
		padding: 60px 20px 50vh;
		display: flex;
		justify-content: center;
		align-items: flex-start;
	}

	.editor {
		width: 100%;
		max-width: 680px;
		min-height: 100%;
		font-family: var(--font-prose);
		font-size: 1.125rem;
		line-height: 1.8;
		color: var(--text);
		outline: none;
		white-space: pre-wrap;
	}

	.editor:empty::before {
		content: attr(data-placeholder);
		color: var(--text-muted);
		pointer-events: none;
	}

	/* Floating toolbar */
	.toolbar {
		position: fixed;
		transform: translate(-50%, -100%);
		display: flex;
		gap: 2px;
		background: var(--text);
		border-radius: 6px;
		padding: 4px;
		z-index: 100;
		box-shadow: 0 2px 8px rgba(0,0,0,0.15);
	}

	.toolbar-btn {
		background: none;
		border: none;
		color: var(--bg);
		font-size: 0.8rem;
		padding: 4px 10px;
		border-radius: 4px;
		cursor: pointer;
		font-family: var(--font-ui);
		transition: background 0.1s;
	}

	.toolbar-btn:hover {
		background: rgba(255,255,255,0.15);
	}

	/* Suggestion panel */
	.suggestion {
		position: fixed;
		background: var(--bg);
		border: 1px solid var(--border);
		border-radius: 8px;
		box-shadow: 0 4px 16px rgba(0,0,0,0.12);
		z-index: 100;
		overflow: hidden;
	}

	.suggestion-text {
		margin: 12px;
		padding: 12px 14px;
		font-family: var(--font-prose);
		font-size: 1rem;
		line-height: 1.7;
		color: var(--text);
		white-space: pre-wrap;
		overflow-y: auto;
		border: 1px solid var(--border);
		border-radius: 6px;
	}

	.suggestion-cursor {
		display: inline-block;
		animation: blink 1s step-end infinite;
		color: var(--accent);
	}

	@keyframes blink {
		0%, 100% { opacity: 1; }
		50% { opacity: 0; }
	}

	.suggestion-actions {
		display: flex;
		gap: 8px;
		padding: 10px 16px;
		border-top: 1px solid var(--border);
		background: var(--surface);
	}

	.suggestion-btn {
		padding: 6px 16px;
		border: none;
		border-radius: 5px;
		font-size: 0.8rem;
		font-family: var(--font-ui);
		cursor: pointer;
		transition: opacity 0.15s;
	}

	.suggestion-btn:disabled {
		opacity: 0.4;
		cursor: default;
	}

	.suggestion-btn--accept {
		background: var(--accent);
		color: white;
	}

	.suggestion-btn--accept:hover:not(:disabled) { opacity: 0.85; }

	.suggestion-btn--discard {
		background: var(--border);
		color: var(--text);
	}

	.suggestion-btn--discard:hover { opacity: 0.7; }

	/* Generating indicator */
	.generating {
		position: fixed;
		bottom: calc(var(--chat-bar-height) + 12px);
		left: 50%;
		transform: translateX(-50%);
		display: flex;
		align-items: center;
		gap: 10px;
		background: var(--surface);
		border: 1px solid var(--border);
		border-radius: 20px;
		padding: 6px 14px;
		font-size: 0.8rem;
		color: var(--text-muted);
		z-index: 100;
	}

	.generating button {
		background: none;
		border: none;
		cursor: pointer;
		color: var(--accent);
		font-size: 0.8rem;
		font-family: var(--font-ui);
		padding: 0;
	}

	/* Left panel */
	.left-panel {
		display: flex;
		flex-direction: row;
		border-right: 1px solid var(--border);
		background: var(--surface);
		width: 28px;
		transition: width 0.2s ease;
		flex-shrink: 0;
		overflow: hidden;
	}

	.left-panel.expanded {
		width: var(--panel-width);
	}

	.panel-content {
		width: var(--panel-width);
		flex-shrink: 0;
		overflow: hidden;
		padding: 16px 12px;
		display: flex;
		flex-direction: column;
		gap: 24px;
	}

	.panel-section {
		display: flex;
		flex-direction: column;
		gap: 4px;
		flex-shrink: 0;
	}

	.panel-section--grow {
		flex: 1;
		min-height: 0;
	}

	.panel-section--bottom {
		flex-shrink: 0;
	}

	.panel-section-header {
		display: flex;
		align-items: center;
		justify-content: space-between;
		font-size: 0.7rem;
		font-weight: 600;
		text-transform: uppercase;
		letter-spacing: 0.06em;
		color: var(--text-muted);
		padding: 0 10px;
		margin-bottom: 2px;
	}

	.btn-icon {
		background: none;
		border: none;
		cursor: pointer;
		color: var(--text-muted);
		font-size: 1.1rem;
		line-height: 1;
		padding: 2px 4px;
		border-radius: 4px;
		transition: color 0.15s, background 0.15s;
	}

	.btn-icon:hover {
		color: var(--text);
		background: var(--border);
	}

	.nav-list {
		list-style: none;
		display: flex;
		flex-direction: column;
		gap: 1px;
	}

	.nav-list--scroll {
		overflow-y: auto;
		flex: 1;
		min-height: 0;
	}

	.nav-item {
		padding: 7px 10px;
		border-radius: 5px;
		font-size: 0.875rem;
		cursor: pointer;
		color: var(--text);
		transition: background 0.15s;
	}

	.nav-item:hover { background: var(--border); }
	.nav-item.active { background: var(--border); font-weight: 500; }

	.nav-item--deletable {
		display: flex;
		align-items: center;
		gap: 4px;
	}

	.nav-item-num {
		font-size: 0.7rem;
		color: var(--text-muted);
		min-width: 14px;
		flex-shrink: 0;
		user-select: none;
	}

	.nav-item-label {
		flex: 1;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.nav-item-delete {
		display: none;
		background: none;
		border: none;
		cursor: pointer;
		color: var(--text-muted);
		font-size: 1rem;
		line-height: 1;
		padding: 0 2px;
		border-radius: 3px;
		flex-shrink: 0;
		transition: color 0.15s;
	}

	.nav-item--deletable:hover .nav-item-delete { display: block; }
	.nav-item-delete:hover { color: var(--text); }

	.panel-empty {
		font-size: 0.8rem;
		color: var(--text-muted);
		padding: 4px 10px;
	}

	.panel-header {
		display: flex;
		align-items: center;
		justify-content: space-between;
		padding: 12px 8px 12px 12px;
		flex-shrink: 0;
		border-bottom: 1px solid var(--border);
		gap: 8px;
	}


	.panel-toggle {
		display: flex;
		align-items: center;
		justify-content: center;
		width: 26px;
		height: 26px;
		background: none;
		border: none;
		cursor: pointer;
		color: var(--text-muted);
		border-radius: 5px;
		transition: color 0.15s, background 0.15s;
	}

	.panel-toggle:hover { color: var(--text); background: var(--border); }

	.panel-toggle--collapsed {
		width: 28px;
		height: 28px;
		margin: 8px auto 0;
		border-radius: 5px;
	}

	/* Settings */
	.settings {
		width: 100%;
		max-width: 560px;
		display: flex;
		flex-direction: column;
		gap: 28px;
	}

	.settings-header {
		display: flex;
		align-items: center;
		justify-content: space-between;
	}

	.settings-tabs {
		display: flex;
		gap: 2px;
		border-bottom: 1px solid var(--border);
		margin-bottom: 4px;
	}

	.settings-tab {
		background: none;
		border: none;
		padding: 6px 12px;
		font-size: 0.8rem;
		font-family: var(--font-ui);
		color: var(--text-muted);
		cursor: pointer;
		border-bottom: 2px solid transparent;
		margin-bottom: -1px;
		transition: color 0.15s;
	}

	.settings-tab:hover { color: var(--text); }
	.settings-tab.active { color: var(--text); border-bottom-color: var(--accent); }

	.settings-title {
		font-size: 1.125rem;
		font-weight: 600;
		color: var(--text);
	}

	.settings-close {
		display: flex;
		align-items: center;
		justify-content: center;
		width: 28px;
		height: 28px;
		background: none;
		border: none;
		cursor: pointer;
		color: var(--text-muted);
		border-radius: 5px;
		transition: color 0.15s, background 0.15s;
	}

	.settings-close:hover {
		color: var(--text);
		background: var(--border);
	}

	.settings-group {
		display: flex;
		flex-direction: column;
		gap: 8px;
	}

	.settings-label {
		font-size: 0.8rem;
		font-weight: 600;
		color: var(--text-muted);
		text-transform: uppercase;
		letter-spacing: 0.05em;
	}

	.settings-label--section {
		color: var(--text);
		font-size: 0.875rem;
		text-transform: none;
		letter-spacing: 0;
	}

	.settings-subgroup {
		display: flex;
		flex-direction: column;
		gap: 8px;
	}

	.settings-input {
		padding: 8px 10px;
		border: 1px solid var(--border);
		border-radius: 5px;
		background: var(--bg);
		color: var(--text);
		font-size: 0.875rem;
		font-family: var(--font-ui);
		outline: none;
		width: 100%;
	}

	.settings-input:focus { border-color: var(--accent); }
	.settings-textarea { resize: vertical; min-height: 80px; line-height: 1.5; }
	.settings-select { cursor: pointer; }

	.settings-hint {
		font-size: 0.8rem;
		color: var(--text-muted);
		line-height: 1.6;
		margin: 0;
	}

	.settings-hint code {
		font-family: monospace;
		font-size: 0.8rem;
		background: var(--border);
		padding: 1px 5px;
		border-radius: 3px;
		color: var(--text);
	}

	.settings-actions {
		display: flex;
		justify-content: flex-end;
	}

	.btn-save {
		padding: 8px 24px;
		background: var(--accent);
		color: white;
		border: none;
		border-radius: 5px;
		font-size: 0.875rem;
		font-family: var(--font-ui);
		cursor: pointer;
		transition: opacity 0.15s;
	}

	.btn-save:hover { opacity: 0.85; }

	/* Right panel (drafts) */
	.right-panel-outer {
		position: relative;
		display: flex;
		flex-direction: row;
		flex-shrink: 0;
	}

	.sync-memory-btn {
		position: absolute;
		top: 8px;
		left: -52px;
		z-index: 10;
		width: 48px;
		height: 48px;
		display: flex;
		align-items: center;
		justify-content: center;
		background: var(--surface);
		border: 1px solid var(--border);
		border-radius: 4px;
		cursor: pointer;
		color: var(--text-muted);
		padding: 0;
		transition: color 0.15s, opacity 0.15s;
	}

	.sync-memory-btn:hover {
		color: var(--text);
	}

	.sync-memory-btn.syncing {
		cursor: default;
	}

	.sync-memory-btn.syncing svg {
		animation: spin 1s linear infinite;
	}

	@keyframes spin {
		from { transform: rotate(0deg); }
		to   { transform: rotate(360deg); }
	}

	.right-panel {
		display: flex;
		flex-direction: row;
		border-left: 1px solid var(--border);
		background: var(--surface);
		width: 28px;
		transition: width 0.2s ease;
		flex-shrink: 0;
		overflow: hidden;
	}

	.right-panel.expanded {
		width: var(--panel-width);
	}

	.draft-create {
		display: flex;
		gap: 6px;
		padding: 8px 12px;
		border-bottom: 1px solid var(--border);
	}

	.draft-name-input {
		flex: 1;
		padding: 5px 8px;
		border: 1px solid var(--border);
		border-radius: 5px;
		background: var(--bg);
		color: var(--text);
		font-size: 0.8rem;
		font-family: var(--font-ui);
	}

	.draft-name-input:focus {
		outline: none;
		border-color: var(--accent);
	}

	.draft-create-btn {
		padding: 5px 10px;
		background: var(--accent);
		color: white;
		border: none;
		border-radius: 5px;
		cursor: pointer;
		font-size: 0.8rem;
		font-family: var(--font-ui);
	}

	.draft-create-btn:hover { opacity: 0.85; }

	.draft-list {
		list-style: none;
		display: flex;
		flex-direction: column;
		overflow-y: auto;
		flex: 1;
		min-height: 0;
		padding: 8px 0;
	}

	.draft-item {
		display: flex;
		flex-direction: column;
		gap: 4px;
		padding: 8px 12px;
		border-radius: 5px;
		margin: 0 4px;
		transition: background 0.15s;
	}

	.draft-item:hover { background: var(--border); }

	.draft-item-info {
		display: flex;
		flex-direction: column;
		gap: 2px;
	}

	.draft-item-title {
		font-size: 0.875rem;
		color: var(--text);
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.draft-item-date {
		font-size: 0.75rem;
		color: var(--text-muted);
	}

	.draft-item-actions {
		display: none;
		gap: 4px;
	}

	.draft-item:hover .draft-item-actions { display: flex; }

	.draft-action-btn {
		padding: 3px 8px;
		font-size: 0.75rem;
		font-family: var(--font-ui);
		border: 1px solid var(--border);
		border-radius: 4px;
		background: var(--bg);
		color: var(--text);
		cursor: pointer;
		transition: background 0.15s;
	}

	.draft-action-btn:hover { background: var(--border); }

	.draft-action-btn--delete {
		color: var(--text-muted);
		border-color: transparent;
		background: none;
	}

	.draft-action-btn--delete:hover { color: var(--text); background: var(--border); }

	/* Chat */
	.chat-panel {
		position: absolute;
		bottom: 0;
		left: 0;
		right: 0;
		background: var(--surface);
		border-top: 1px solid var(--border);
		display: flex;
		flex-direction: column;
		height: var(--chat-bar-height);
		transition: height 0.2s ease;
	}

	.chat-panel.expanded { height: 320px; } /* overridden by inline style when resized */

	.chat-resize-handle {
		position: absolute;
		top: 0;
		left: 0;
		right: 0;
		height: 5px;
		cursor: ns-resize;
		z-index: 10;
		transition: background 0.15s;
	}

	.chat-resize-handle:hover {
		background: var(--accent);
		opacity: 0.3;
	}

	.chat-bar {
		height: var(--chat-bar-height);
		flex-shrink: 0;
		display: flex;
		align-items: center;
		gap: 8px;
		padding: 0 16px;
		background: none;
		border: none;
		cursor: pointer;
		color: var(--text-muted);
		font-family: var(--font-ui);
		font-size: 0.8rem;
		text-align: left;
		width: 100%;
		transition: color 0.15s;
	}

	.chat-bar:hover { color: var(--text); }
	.chat-bar-label { flex: 1; }

	.chat-bar-chevron {
		transition: transform 0.2s ease;
		display: flex;
		align-items: center;
	}

	.chat-content {
		flex: 1;
		display: flex;
		flex-direction: column;
		overflow: hidden;
		border-top: 1px solid var(--border);
	}

	.chat-messages {
		flex: 1;
		overflow-y: auto;
		padding: 12px 16px;
		display: flex;
		flex-direction: column;
		gap: 12px;
	}

	.chat-empty { font-size: 0.8rem; color: var(--text-muted); }

	.chat-msg { display: flex; flex-direction: column; gap: 2px; }

	.chat-msg-role {
		font-size: 0.7rem;
		font-weight: 600;
		text-transform: uppercase;
		letter-spacing: 0.05em;
		color: var(--text-muted);
	}

	.chat-msg--assistant .chat-msg-role { color: var(--accent); }

	.chat-msg-content {
		font-size: 0.875rem;
		color: var(--text);
		line-height: 1.5;
		white-space: pre-wrap;
	}

	.chat-input-row {
		display: flex;
		gap: 8px;
		padding: 10px 16px;
		border-top: 1px solid var(--border);
	}

	.chat-input {
		flex: 1;
		padding: 7px 10px;
		border: 1px solid var(--border);
		border-radius: 5px;
		background: var(--bg);
		color: var(--text);
		font-size: 0.875rem;
		font-family: var(--font-ui);
		outline: none;
	}

	.chat-input:focus { border-color: var(--accent); }

	.chat-send {
		padding: 7px 14px;
		background: var(--accent);
		color: white;
		border: none;
		border-radius: 5px;
		font-size: 0.875rem;
		cursor: pointer;
		font-family: var(--font-ui);
		transition: opacity 0.15s;
	}

	.chat-send:hover { opacity: 0.85; }
	.chat-send:disabled { opacity: 0.5; cursor: default; }

	/* Thinking dots */
	.thinking {
		display: inline-flex;
		align-items: center;
		gap: 4px;
		padding: 2px 0;
	}

	.thinking span {
		width: 6px;
		height: 6px;
		border-radius: 50%;
		background: var(--text-muted);
		animation: thinking-bounce 1.2s ease-in-out infinite;
	}

	.thinking span:nth-child(2) { animation-delay: 0.2s; }
	.thinking span:nth-child(3) { animation-delay: 0.4s; }

	@keyframes thinking-bounce {
		0%, 80%, 100% { transform: translateY(0); opacity: 0.4; }
		40% { transform: translateY(-5px); opacity: 1; }
	}

	/* Panel title button */
	.panel-title-btn {
		display: flex;
		align-items: center;
		gap: 5px;
		flex: 1;
		overflow: hidden;
		background: none;
		border: none;
		cursor: pointer;
		color: var(--text);
		font-family: var(--font-ui);
		font-size: 0.875rem;
		font-weight: 600;
		padding: 4px 6px;
		border-radius: 4px;
		text-align: left;
		transition: background 0.15s;
		min-width: 0;
	}

	.panel-title-btn:hover { background: var(--border); }

	.panel-title-name {
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
		flex: 1;
	}

	/* Project switcher dropdown */
	.project-menu {
		position: fixed;
		background: var(--bg);
		border: 1px solid var(--border);
		border-radius: 8px;
		box-shadow: 0 4px 16px rgba(0,0,0,0.12);
		z-index: 200;
		overflow: hidden;
		padding: 4px 0;
	}

	.project-menu-row {
		display: flex;
		align-items: center;
		padding-right: 6px;
		transition: background 0.15s;
	}

	.project-menu-row:hover { background: var(--border); }

	.project-menu-item {
		display: flex;
		align-items: center;
		flex: 1;
		gap: 6px;
		padding: 8px 12px;
		font-size: 0.875rem;
		cursor: pointer;
		color: var(--text);
		font-family: var(--font-ui);
		min-width: 0;
	}

	.project-menu-item.active { font-weight: 600; }

	.project-menu-name {
		flex: 1;
		overflow: hidden;
		text-overflow: ellipsis;
		white-space: nowrap;
	}

	.project-menu-action,
	.project-menu-delete {
		display: none;
		background: none;
		border: none;
		cursor: pointer;
		color: var(--text-muted);
		font-size: 1rem;
		line-height: 1;
		padding: 0 2px;
		border-radius: 3px;
		flex-shrink: 0;
		transition: color 0.15s;
	}

	.project-menu-row:hover .project-menu-action,
	.project-menu-row:hover .project-menu-delete { display: block; }

	.project-menu-action:hover,
	.project-menu-delete:hover { color: var(--text); }

	.project-menu-divider {
		height: 1px;
		background: var(--border);
		margin: 4px 0;
	}

	.project-menu-item--new {
		color: var(--text-muted);
		font-size: 0.8rem;
	}

	.project-menu-create {
		display: flex;
		gap: 6px;
		padding: 6px 10px;
	}

	.project-menu-input {
		flex: 1;
		padding: 5px 8px;
		border: 1px solid var(--border);
		border-radius: 4px;
		background: var(--bg);
		color: var(--text);
		font-size: 0.8rem;
		font-family: var(--font-ui);
		outline: none;
	}

	.project-menu-input:focus { border-color: var(--accent); }

	.project-menu-create-btn {
		padding: 5px 10px;
		background: var(--accent);
		color: white;
		border: none;
		border-radius: 4px;
		font-size: 0.8rem;
		font-family: var(--font-ui);
		cursor: pointer;
		white-space: nowrap;
	}
</style>
