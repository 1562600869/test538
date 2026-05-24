const API_BASE = '/api';

let currentTag = '';
let currentSort = 'latest';

function getLikedCardIds() {
    const cookie = document.cookie.split('; ').find(row => row.startsWith('liked_card_ids='));
    if (!cookie) return new Set();
    const value = cookie.split('=')[1];
    return new Set(value ? value.split(',').map(Number) : []);
}

function setLikedCardIds(ids) {
    const value = [...ids].join(',');
    document.cookie = `liked_card_ids=${value}; path=/; max-age=31536000; SameSite=Lax`;
}

document.addEventListener('DOMContentLoaded', () => {
    loadCards();
    loadTags();
    setupEventListeners();
});

function setupEventListeners() {
    document.getElementById('createForm').addEventListener('submit', handleCreateCard);
    document.getElementById('deleteForm').addEventListener('submit', handleDeleteCard);

    document.querySelectorAll('input[name="sort"]').forEach(radio => {
        radio.addEventListener('change', (e) => {
            currentSort = e.target.value;
            loadCards();
        });
    });
}

async function apiRequest(url, options = {}) {
    try {
        const response = await fetch(API_BASE + url, {
            headers: {
                'Content-Type': 'application/json',
            },
            ...options
        });

        if (!response.ok) {
            const errorText = await response.text();
            throw new Error(errorText || `HTTP ${response.status}`);
        }

        return await response.json();
    } catch (error) {
        showToast(error.message, 'error');
        throw error;
    }
}

async function loadCards() {
    const params = new URLSearchParams();
    if (currentTag) params.set('tag', currentTag);
    if (currentSort === 'likes') params.set('sort', 'likes');

    const cards = await apiRequest('/cards?' + params.toString());

    renderCards(cards);
}

async function loadTags() {
    const tags = await apiRequest('/tags');
    renderTags(tags);
}

function renderCards(cards) {
    const container = document.getElementById('cardsContainer');
    const emptyState = document.getElementById('emptyState');
    const countEl = document.getElementById('cardsCount');
    const titleEl = document.getElementById('cardsTitle');

    countEl.textContent = `${cards.length} 张`;
    titleEl.textContent = currentTag ? `#${currentTag} 相关卡片` : '全部卡片';

    if (cards.length === 0) {
        container.innerHTML = '';
        emptyState.classList.remove('hidden');
        return;
    }

    emptyState.classList.add('hidden');
    container.innerHTML = cards.map(card => createCardHTML(card)).join('');

    container.querySelectorAll('.like-btn').forEach(btn => {
        btn.addEventListener('click', () => handleLike(btn));
    });

    container.querySelectorAll('.card-tag').forEach(tag => {
        tag.addEventListener('click', (e) => {
            e.stopPropagation();
            selectTag(tag.dataset.tag);
        });
    });
}

function createCardHTML(card) {
    const date = new Date(card.created_at);
    const dateStr = `${date.getFullYear()}-${String(date.getMonth() + 1).padStart(2, '0')}-${String(date.getDate()).padStart(2, '0')} ${String(date.getHours()).padStart(2, '0')}:${String(date.getMinutes()).padStart(2, '0')}`;

    const isLiked = getLikedCardIds().has(card.id);

    return `
        <div class="card" data-id="${card.id}">
            <div class="card-header">
                <h3>${escapeHTML(card.title)}</h3>
                <span class="card-id">#${card.id}</span>
            </div>
            <div class="card-content">${escapeHTML(card.content)}</div>
            <div class="card-tags">
                ${card.tags_arr.map(tag => `<span class="card-tag" data-tag="${escapeHTML(tag)}">#${escapeHTML(tag)}</span>`).join('')}
            </div>
            <div class="card-footer">
                <span class="card-date">${dateStr}</span>
                <button class="like-btn ${isLiked ? 'liked' : ''}" data-id="${card.id}">
                    ${isLiked ? '❤️' : '🤍'} <span class="like-count">${card.likes}</span>
                </button>
            </div>
        </div>
    `;
}

function renderTags(tags) {
    const tagList = document.getElementById('tagList');
    const allTag = tagList.querySelector('.tag');
    tagList.innerHTML = '';
    tagList.appendChild(allTag);

    tags.sort().forEach(tag => {
        const tagEl = document.createElement('span');
        tagEl.className = 'tag';
        tagEl.dataset.tag = tag;
        tagEl.textContent = `#${tag}`;
        tagEl.addEventListener('click', () => selectTag(tag));
        tagList.appendChild(tagEl);
    });

    allTag.addEventListener('click', () => selectTag(''));
}

function selectTag(tag) {
    currentTag = tag;
    document.querySelectorAll('#tagList .tag').forEach(el => {
        el.classList.toggle('active', el.dataset.tag === tag);
    });
    loadCards();
}

async function handleCreateCard(e) {
    e.preventDefault();

    const title = document.getElementById('title').value.trim();
    const content = document.getElementById('content').value.trim();
    const tags = document.getElementById('tags').value.trim();

    if (!title || !content) {
        showToast('标题和内容不能为空', 'error');
        return;
    }

    try {
        const result = await apiRequest('/cards', {
            method: 'POST',
            body: JSON.stringify({ title, content, tags })
        });

        document.getElementById('createForm').reset();
        document.getElementById('newEditCode').textContent = result.edit_code;
        document.getElementById('editCodeAlert').classList.remove('hidden');

        showToast(`发布成功！卡片ID: ${result.id}`, 'success');
        loadCards();
        loadTags();

        setTimeout(() => {
            document.getElementById('editCodeAlert').classList.add('hidden');
        }, 10000);
    } catch (e) {
        // Error already shown
    }
}

async function handleDeleteCard(e) {
    e.preventDefault();

    const id = document.getElementById('deleteId').value;
    const editCode = document.getElementById('deleteCode').value.trim();

    if (!id || !editCode) {
        showToast('请填写卡片ID和编辑码', 'error');
        return;
    }

    if (!confirm(`确定要删除卡片 #${id} 吗？此操作不可撤销。`)) {
        return;
    }

    try {
        await apiRequest(`/cards/${id}`, {
            method: 'DELETE',
            body: JSON.stringify({ edit_code: editCode })
        });

        document.getElementById('deleteForm').reset();
        showToast('删除成功', 'success');
        loadCards();
        loadTags();
    } catch (e) {
        // Error already shown
    }
}

async function handleLike(btn) {
    const cardId = parseInt(btn.dataset.id);
    const likedIds = getLikedCardIds();
    const isLiked = likedIds.has(cardId);

    btn.disabled = true;

    try {
        let result;
        if (isLiked) {
            result = await apiRequest(`/cards/${cardId}/like`, {
                method: 'DELETE'
            });
            likedIds.delete(cardId);
        } else {
            result = await apiRequest(`/cards/${cardId}/like`, {
                method: 'POST'
            });
            likedIds.add(cardId);
        }

        setLikedCardIds(likedIds);

        btn.querySelector('.like-count').textContent = result.likes;
        if (isLiked) {
            btn.classList.remove('liked');
            btn.innerHTML = `🤍 <span class="like-count">${result.likes}</span>`;
        } else {
            btn.classList.add('liked');
            btn.innerHTML = `❤️ <span class="like-count">${result.likes}</span>`;
        }
    } catch (e) {
        // Error already shown
    } finally {
        btn.disabled = false;
    }
}

function showToast(message, type = 'info') {
    const toast = document.getElementById('toast');
    toast.textContent = message;
    toast.className = `toast ${type}`;

    setTimeout(() => {
        toast.classList.add('hidden');
    }, 3000);
}

function escapeHTML(str) {
    const div = document.createElement('div');
    div.textContent = str;
    return div.innerHTML;
}
