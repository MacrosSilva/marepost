import type { ScreenshotDocument } from '@openpost/query-catalog';
import { m } from '$lib/paraglide/messages';
export type TemplateID = Exclude<ScreenshotDocument['template_id'], 'meme'>;
export type Conversation = NonNullable<ScreenshotDocument['conversation']>;
export type Receipt = NonNullable<ScreenshotDocument['receipt']>;
export type StatusPage = NonNullable<ScreenshotDocument['status_page']>;
export const TEMPLATE_IDS: TemplateID[] = ['messages', 'group-chat', 'receipt', 'status-page'];
export const TEMPLATE_WIDTH = 540;
export const EXPORT_SCALE = 2;
export const MAX_EXPORT_HEIGHT = 8192;
export function templateName(id: string): string {
	switch (id) {
		case 'meme':
			return m.media_picker_meme();
		case 'messages':
			return m.templates_messages();
		case 'group-chat':
			return m.templates_group_chat();
		case 'receipt':
			return m.templates_receipt();
		case 'status-page':
			return m.templates_status_page();
		default:
			return m.templates_title();
	}
}
export function newDocument(templateID: TemplateID): ScreenshotDocument {
	const common = {
		schema_version: 1,
		template_id: templateID,
		title: templateName(templateID),
		appearance: 'light',
		frame: 'natural',
		text_size: 'normal'
	} as const;
	switch (templateID) {
		case 'messages':
		case 'group-chat': {
			const group = templateID === 'group-chat';
			return {
				...common,
				conversation: {
					name: group ? 'Grupo dos fundadores' : 'Investidor-anjo',
					timestamp: 'Hoje 10:19',
					show_header: true,
					read_receipt: 'Lida 10:21',
					self_id: 'me',
					people: [
						{ id: 'me', name: 'Me' },
						{ id: 'alex', name: 'Alex' },
						...(group ? [{ id: 'sam', name: 'Sam' }] : [])
					],
					messages: group
						? [
								{ id: 'a', sender_id: 'me', text: 'Finalmente lançamos.' },
								{
									id: 'b',
									sender_id: 'alex',
									text: 'Parabéns! Quantos usuários?'
								},
								{ id: 'c', sender_id: 'me', text: 'Três. Contando com a gente.' },
								{ id: 'd', sender_id: 'sam', text: 'Eu criei duas contas.' }
							]
						: [
								{ id: 'a', sender_id: 'me', text: 'Acabamos de chegar a 10 mil usuários.' },
								{
									id: 'b',
									sender_id: 'alex',
									text: 'Incrível. E a receita?'
								},
								{ id: 'c', sender_id: 'me', text: 'Acabamos de chegar a 10 mil usuários.' },
								{
									id: 'd',
									sender_id: 'alex',
									text: 'Entendi o recado.'
								}
							]
				}
			};
		}
		case 'receipt':
			return {
				...common,
				receipt: {
					business: 'Café Nascer do Sol',
					address: 'Rua das Flores, 415, São Paulo',
					timestamp: '26 set. 2026 · 10:23',
					order: '#4782',
					currency: 'USD',
					tax_percent: 8.25,
					custom_total: '',
					footer: 'Obrigado por apoiar um pequeno negócio.',
					items: [
						{
							id: 'a',
							name: 'Espresso duplo',
							quantity: 1,
							amount_cents: 900
						},
						{
							id: 'b',
							name: 'Uma ótima ideia',
							quantity: 1,
							amount_cents: 1000000
						}
					]
				}
			};
		case 'status-page':
			return {
				...common,
				status_page: {
					name: 'Status da Startup',
					headline: 'Níveis elevados de otimismo',
					severity: 'degraded',
					updates: [
						{
							id: 'a',
							stage: 'Monitorando',
							text: 'A demonstração funcionou. Estamos acompanhando a situação de perto.',
							timestamp: '26 set. 2026 · 10:23 UTC'
						},
						{
							id: 'b',
							stage: 'Identificado',
							text: 'O problema parece ser um produto que funciona.',
							timestamp: '26 set. 2026 · 10:15 UTC'
						},
						{
							id: 'c',
							stage: 'Investigando',
							text: 'Estamos investigando relatos de usuários de verdade.',
							timestamp: '26 set. 2026 · 10:00 UTC'
						}
					]
				}
			};
	}
}
export function receiptTotals(receipt: Receipt) {
	const subtotal = (receipt.items ?? []).reduce(
		(sum, item) => sum + item.quantity * item.amount_cents,
		0
	);
	const tax = Math.round((subtotal * receipt.tax_percent) / 100);
	return { subtotal, tax, total: subtotal + tax };
}
export function receiptMoney(amount: number, currency: Receipt['currency']) {
	return new Intl.NumberFormat('pt-BR', { style: 'currency', currency }).format(amount / 100);
}
export function moveRow<T>(rows: T[], index: number, direction: -1 | 1): T[] {
	const next = index + direction;
	if (next < 0 || next >= rows.length) return rows;
	const result = rows.slice();
	[result[index], result[next]] = [result[next], result[index]];
	return result;
}
export function pasteConversation(text: string, conversation: Conversation): Conversation {
	const people = (conversation.people ?? []).map((person) => ({ ...person }));
	const messages: NonNullable<Conversation['messages']> = [];
	for (const line of text.trim().split(/\r?\n/)) {
		const match = /^([^:\n]{1,100}):\s*(.*)$/.exec(line);
		if (!match) {
			const previous = messages.at(-1);
			if (!previous) throw new Error(m.templates_paste_invalid());
			previous.text += `\n${line}`;
			continue;
		}
		const name = match[1].trim();
		let person = people.find(
			(person) => person.name.toLocaleLowerCase() === name.toLocaleLowerCase()
		);
		if (!person) {
			person = { id: crypto.randomUUID(), name };
			people.push(person);
		}
		messages.push({
			id: crypto.randomUUID(),
			sender_id: person.id,
			text: match[2]
		});
	}
	if (
		!messages.length ||
		messages.length > 80 ||
		people.length > 12 ||
		messages.some((message) => message.text.length > 2000)
	)
		throw new Error(m.templates_paste_invalid());
	return { ...conversation, people, messages };
}
