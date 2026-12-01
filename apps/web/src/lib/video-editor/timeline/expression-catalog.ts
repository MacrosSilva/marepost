/**
 * Per-property expression presets and authoring guide.
 *
 * Ported from FreeCut (MIT)
 * `features/keyframes/components/dopesheet-editor/dopesheet-expression-catalog.ts`.
 * Property keys are mapped to our {@link DirectLinkableProperty} domain; preset
 * sources are verbatim so they evaluate identically in our expression parser.
 */
import type { DirectLinkableProperty } from '$lib/video-editor/project/types';

export type ExpressionPresetGroup = 'Adjust' | 'Motion' | 'Timing';

export interface ExpressionPreset {
	label: string;
	source: string;
	group: ExpressionPresetGroup;
	description: string;
}

const DEFAULT_SCALAR_PRESETS: readonly ExpressionPreset[] = [
	{ label: 'Somar 50', source: 'value + 50', group: 'Adjust', description: 'Soma um valor fixo.' },
	{
		label: 'Subtrair 50',
		source: 'value - 50',
		group: 'Adjust',
		description: 'Subtrai um valor fixo.'
	},
	{
		label: 'Dobrar',
		source: 'value * 2',
		group: 'Adjust',
		description: 'Dobra o valor definido.'
	},
	{
		label: 'Metade',
		source: 'value * 0.5',
		group: 'Adjust',
		description: 'Divide o valor definido por dois.'
	},
	{
		label: 'Limitar entre 0 e 100',
		source: 'clamp(value, 0, 100)',
		group: 'Adjust',
		description: 'Mantém o resultado entre 0 e 100.'
	},
	{
		label: 'Oscilação suave',
		source: 'value + sin(time * 6.283) * 20',
		group: 'Motion',
		description: 'Oscila suavemente em torno do valor definido, uma vez por segundo.'
	},
	{
		label: 'Oscilação rápida',
		source: 'value + sin(time * 12.566) * 10',
		group: 'Motion',
		description: 'Uma oscilação menor, com dois ciclos por segundo.'
	},
	{
		label: 'Quique para cima',
		source: 'value + abs(sin(time * 6.283)) * 20',
		group: 'Motion',
		description: 'Quica acima do valor definido.'
	},
	{
		label: 'Aumentar com o tempo',
		source: 'value + time * 20',
		group: 'Timing',
		description: 'Soma 20 unidades por segundo.'
	},
	{
		label: 'Aumentar por quadro',
		source: 'value + frame * 2',
		group: 'Timing',
		description: 'Soma duas unidades a cada quadro da composição.'
	},
	{
		label: 'Ir até 100',
		source: 'lerp(value, 100, clamp(time / 2, 0, 1))',
		group: 'Timing',
		description: 'Vai até 100 nos dois primeiros segundos.'
	}
];

const POSITION_PRESETS: readonly ExpressionPreset[] = [
	{
		label: 'Deslocar para a direita',
		source: 'value + [100, 0]',
		group: 'Adjust',
		description: 'Move 100 px para a direita.'
	},
	{
		label: 'Deslocar para baixo',
		source: 'value + [0, 100]',
		group: 'Adjust',
		description: 'Move 100 px para baixo.'
	},
	{
		label: 'Balanço horizontal',
		source: 'value + [sin(time * 6.283) * 50, 0]',
		group: 'Motion',
		description: 'Vai para a esquerda e para a direita uma vez por segundo.'
	},
	{
		label: 'Balanço vertical',
		source: 'value + [0, sin(time * 6.283) * 50]',
		group: 'Motion',
		description: 'Sobe e desce uma vez por segundo.'
	},
	{
		label: 'Órbita circular',
		source: 'value + [cos(time * 6.283) * 100, sin(time * 6.283) * 100]',
		group: 'Motion',
		description: 'Gira em torno da posição definida.'
	},
	{
		label: 'Órbita elíptica',
		source: 'value + [cos(time * 6.283) * 140, sin(time * 6.283) * 60]',
		group: 'Motion',
		description: 'Segue uma órbita elíptica larga.'
	},
	{
		label: 'Quique para cima',
		source: 'value + [0, abs(sin(time * 6.283)) * 80]',
		group: 'Motion',
		description: 'Quica para baixo a partir da posição definida.'
	},
	{
		label: 'Deslizar até a origem',
		source: 'lerp(value, [0, 0], clamp(time / 2, 0, 1))',
		group: 'Timing',
		description: 'Desliza até a origem da composição em dois segundos.'
	}
];

const ANCHOR_PRESETS: readonly ExpressionPreset[] = POSITION_PRESETS.map((preset) => ({
	...preset,
	source: preset.source.replaceAll('100', '50').replaceAll('140', '70').replaceAll('80', '40'),
	description: preset.description.replaceAll('100 px', '50 px')
}));

const SCALE_PRESETS: readonly ExpressionPreset[] = [
	{
		label: 'Aumentar 10%',
		source: 'value * 1.1',
		group: 'Adjust',
		description: 'Aumenta os dois eixos em 10%.'
	},
	{
		label: 'Diminuir 10%',
		source: 'value * 0.9',
		group: 'Adjust',
		description: 'Diminui os dois eixos em 10%.'
	},
	{
		label: 'Voltar a 100%',
		source: '[100, 100]',
		group: 'Adjust',
		description: 'Volta os dois eixos para 100%.'
	},
	{
		label: 'Respiração suave',
		source: 'value * (1 + sin(time * 6.283) * 0.05)',
		group: 'Motion',
		description: 'Uma pulsação de tamanho sutil, um ciclo por segundo.'
	},
	{
		label: 'Pulsação forte',
		source: 'value * (1 + sin(time * 6.283) * 0.15)',
		group: 'Motion',
		description: 'Uma pulsação de tamanho marcante.'
	},
	{
		label: 'Pulsação para cima',
		source: 'value * (1 + abs(sin(time * 6.283)) * 0.15)',
		group: 'Motion',
		description: 'Pulsa acima do tamanho definido, sem diminuir.'
	},
	{
		label: 'Eixos alternados',
		source: 'value * [1 + sin(time * 6.283) * 0.1, 1 + cos(time * 6.283) * 0.1]',
		group: 'Motion',
		description: 'Alterna o tamanho entre os eixos X e Y.'
	},
	{
		label: 'Crescer com o tempo',
		source: 'value * (1 + time * 0.05)',
		group: 'Timing',
		description: 'Cresce 5% do tamanho definido por segundo.'
	},
	{
		label: 'Acomodar em 100%',
		source: 'lerp(value, [100, 100], clamp(time / 2, 0, 1))',
		group: 'Timing',
		description: 'Leva os dois eixos a 100% em dois segundos.'
	}
];

const ROTATION_PRESETS: readonly ExpressionPreset[] = [
	{
		label: 'Um quarto de volta',
		source: 'value + 90',
		group: 'Adjust',
		description: 'Soma 90 graus.'
	},
	{
		label: 'Meia volta',
		source: 'value + 180',
		group: 'Adjust',
		description: 'Soma 180 graus.'
	},
	{
		label: 'Inverter',
		source: '-value',
		group: 'Adjust',
		description: 'Inverte o ângulo definido.'
	},
	{
		label: 'Girar no sentido horário',
		source: 'value + time * 45',
		group: 'Motion',
		description: 'Gira no sentido horário a 45° por segundo.'
	},
	{
		label: 'Giro rápido',
		source: 'value + time * 180',
		group: 'Motion',
		description: 'Gira no sentido horário a 180° por segundo.'
	},
	{
		label: 'Sentido anti-horário',
		source: 'value - time * 45',
		group: 'Motion',
		description: 'Gira no sentido anti-horário a 45° por segundo.'
	},
	{
		label: 'Balanço suave',
		source: 'value + sin(time * 6.283) * 15',
		group: 'Motion',
		description: 'Balança 15° em torno do ângulo definido.'
	},
	{
		label: 'Tremida rápida',
		source: 'value + sin(time * 18.849) * 6',
		group: 'Motion',
		description: 'Uma tremida pequena, três ciclos por segundo.'
	},
	{
		label: 'Girar por quadro',
		source: 'value + frame * 2',
		group: 'Timing',
		description: 'Soma dois graus a cada quadro da composição.'
	}
];

const OPACITY_PRESETS: readonly ExpressionPreset[] = [
	{
		label: 'Metade da opacidade',
		source: 'value * 0.5',
		group: 'Adjust',
		description: 'Divide a opacidade definida por dois.'
	},
	{
		label: 'Inverter opacidade',
		source: '1 - value',
		group: 'Adjust',
		description: 'Inverte um valor de opacidade entre 0 e 1.'
	},
	{
		label: 'Limitar à faixa válida',
		source: 'clamp(value, 0, 1)',
		group: 'Adjust',
		description: 'Mantém a opacidade entre 0 e 1.'
	},
	{
		label: 'Pulsação suave',
		source: 'clamp(value + sin(time * 6.283) * 0.2, 0, 1)',
		group: 'Motion',
		description: 'Pulsa a opacidade suavemente uma vez por segundo.'
	},
	{
		label: 'Pulsação forte',
		source: 'clamp(value + sin(time * 6.283) * 0.4, 0, 1)',
		group: 'Motion',
		description: 'Pulsa a opacidade com força uma vez por segundo.'
	},
	{
		label: 'Piscar suave',
		source: 'abs(sin(time * 3.142))',
		group: 'Motion',
		description: 'Alterna entre transparente e opaco a cada dois segundos.'
	},
	{
		label: 'Piscar rápido',
		source: 'abs(sin(time * 12.566))',
		group: 'Motion',
		description: 'Alterna rapidamente entre transparente e opaco.'
	},
	{
		label: 'Sumir aos poucos',
		source: 'clamp(value - time * 0.25, 0, 1)',
		group: 'Timing',
		description: 'Reduz a opacidade em 0,25 por segundo.'
	},
	{
		label: 'Aparecer aos poucos',
		source: 'clamp(value + time * 0.25, 0, 1)',
		group: 'Timing',
		description: 'Aumenta a opacidade em 0,25 por segundo.'
	}
];

const PERCENT_PRESETS: readonly ExpressionPreset[] = [
	{
		label: 'Limitar entre 0 e 100',
		source: 'clamp(value, 0, 100)',
		group: 'Adjust',
		description: 'Mantém o valor numa faixa de porcentagem.'
	},
	{
		label: 'Metade',
		source: 'value * 0.5',
		group: 'Adjust',
		description: 'Divide o valor definido por dois.'
	},
	{
		label: 'Pulsação suave',
		source: 'clamp(value + sin(time * 6.283) * 15, 0, 100)',
		group: 'Motion',
		description: 'Pulsa dentro da faixa de 0 a 100.'
	},
	{
		label: 'Vaivém completo',
		source: 'abs(sin(time * 3.142)) * 100',
		group: 'Motion',
		description: 'Vai e volta suavemente entre 0 e 100.'
	},
	{
		label: 'Revelar com o tempo',
		source: 'clamp(value + time * 20, 0, 100)',
		group: 'Timing',
		description: 'Aumenta 20 por segundo, até no máximo 100.'
	}
];

const OFFSET_PRESETS: readonly ExpressionPreset[] = [
	{
		label: 'Um quarto de volta',
		source: 'value + 90',
		group: 'Adjust',
		description: 'Desloca o caminho em 90°.'
	},
	{
		label: 'Giro contínuo',
		source: 'value + time * 90',
		group: 'Motion',
		description: 'Gira o deslocamento do caminho a 90° por segundo.'
	},
	{
		label: 'Giro rápido',
		source: 'value + time * 360',
		group: 'Motion',
		description: 'Gira o deslocamento do caminho uma vez por segundo.'
	},
	{
		label: 'Balanço suave',
		source: 'value + sin(time * 6.283) * 45',
		group: 'Motion',
		description: 'Balança o deslocamento do caminho em 45°.'
	}
];

const PROPERTY_PRESETS = {
	position: POSITION_PRESETS,
	anchor: ANCHOR_PRESETS,
	scale: SCALE_PRESETS,
	rotation: ROTATION_PRESETS,
	opacity: OPACITY_PRESETS,
	trimPathStart: PERCENT_PRESETS,
	trimPathEnd: PERCENT_PRESETS,
	taperStartWidth: PERCENT_PRESETS,
	taperEndWidth: PERCENT_PRESETS,
	taperStartLength: PERCENT_PRESETS,
	taperEndLength: PERCENT_PRESETS,
	trimPathOffset: OFFSET_PRESETS
} satisfies Partial<Record<DirectLinkableProperty, readonly ExpressionPreset[]>>;

export function getExpressionPresets(
	property: DirectLinkableProperty
): readonly ExpressionPreset[] {
	// Unkeyed properties (x, y, width, …) fall back to the scalar presets, mirroring
	// FreeCut's `PROPERTY_PRESETS[property] ?? DEFAULT_SCALAR_PRESETS`.
	// SAFETY: keyof covers the closed table above; unkeyed properties yield undefined.
	const presets = PROPERTY_PRESETS[property as keyof typeof PROPERTY_PRESETS];
	return presets ?? DEFAULT_SCALAR_PRESETS;
}

export const EXPRESSION_GUIDE_SECTIONS = [
	{ id: 'basics', label: 'Básico' },
	{ id: 'functions', label: 'Funções' },
	{ id: 'references', label: 'Referências' },
	{ id: 'errors', label: 'Erros' }
] as const;

export type ExpressionGuideSectionId = (typeof EXPRESSION_GUIDE_SECTIONS)[number]['id'];

export interface ExpressionGuideItem {
	title: string;
	syntax: string;
	description: string;
}

export const EXPRESSION_GUIDE_ITEMS = {
	basics: [
		{
			title: 'Current value',
			syntax: 'value',
			description: 'O valor da propriedade antes desta expressão.'
		},
		{ title: 'Seconds', syntax: 'time', description: 'Tempo da composição em segundos.' },
		{ title: 'Frame', syntax: 'frame', description: 'O quadro atual da composição.' },
		{
			title: 'Arithmetic',
			syntax: '+  -  *  /',
			description: 'Combina números ou vetores do mesmo formato.'
		},
		{
			title: 'Vector',
			syntax: '[x, y]',
			description: 'Um valor de dois eixos para Posição, Escala ou Âncora.'
		}
	],
	functions: [
		{
			title: 'Sine / cosine',
			syntax: 'sin(x)  cos(x)',
			description: 'Movimento suave que se repete. Um ciclo tem cerca de 6,283 radianos.'
		},
		{
			title: 'Absolute',
			syntax: 'abs(x)',
			description: 'Transforma valores negativos em positivos; útil para quiques.'
		},
		{
			title: 'Minimum / maximum',
			syntax: 'min(a, b)  max(a, b)',
			description: 'Escolhe o menor ou o maior valor.'
		},
		{
			title: 'Clamp',
			syntax: 'clamp(x, min, max)',
			description: 'Mantém um resultado dentro de uma faixa.'
		},
		{
			title: 'Interpolate',
			syntax: 'lerp(from, to, amount)',
			description: 'Mistura valores; uma quantidade de 0 a 1 fica entre eles.'
		}
	],
	references: [
		{
			title: 'Property reference',
			syntax: 'prop("layer-id", "property")',
			description: 'Lê uma propriedade compatível de uma camada.'
		},
		{
			title: 'Pick property',
			syntax: 'Pick property',
			description: 'Clique no seletor e escolha uma linha de propriedade destacada.'
		},
		{
			title: 'Add an offset',
			syntax: 'prop("…", "x") + 50',
			description: 'Referências podem entrar em contas normais.'
		},
		{
			title: 'Value types',
			syntax: 'scalar ↔ scalar  ·  vector ↔ vector',
			description: 'Referências precisam devolver o mesmo formato de valor do destino.'
		}
	],
	errors: [
		{
			title: 'Wrong value type',
			syntax: '[x, y] vs number',
			description: 'Uma propriedade numérica não pode devolver um vetor, e vice-versa.'
		},
		{
			title: 'Unavailable reference',
			syntax: 'prop("…", "…")',
			description: 'A camada ou propriedade referenciada não existe mais.'
		},
		{
			title: 'Division by zero',
			syntax: 'value / 0',
			description: 'O valor anterior é mantido e Aplicar fica desativado.'
		},
		{
			title: 'Unknown name',
			syntax: 'noise(time)',
			description: 'Só os nomes e funções listados aqui são aceitos.'
		},
		{
			title: 'Invalid draft',
			syntax: 'Apply disabled',
			description: 'Corrija o erro indicado ou Cancele sem mudar a expressão salva.'
		}
	]
} satisfies Record<ExpressionGuideSectionId, readonly ExpressionGuideItem[]>;
