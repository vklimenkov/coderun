package main

/* https://coderun.yandex.ru/selections/algorithm-training-september-2025/problems/cybersecurity

Мама отправила Васю купить продукты в супермаркете и забрать посылку из пункта выдачи
Дорога от дома до супермаркета имеет длину a метров, от дома до пункта выдачи — b метров, а дорога от супермаркета до пункта выдачи —
c метров. Вася может ходить по этим дорогам в любом направлении.

Скорость Васи зависит от того, несет ли он что-нибудь или идёт без груза. Если он не несет ни продукты, ни посылку, то его скорость равна
v0 метров в минуту. Если он несет что-то одно, то его скорость равна v1 метров в минуту. Если он несет и продукты, и посылку, его скорость равна
v2 метров в минуту

Вася может мгновенно купить продукты, получить посылку или занести имеющийся у него груз домой.

Определите минимальное время, за которое Вася может сходить за продуктами и посылкой и вернуться домой.

Формат ввода
В единственной строке ввода записаны шесть целых чисел
a, b, c, v0, v1, v2 — длина дороги от дома до супермаркета, длина дороги от дома до пункта выдачи, длина дороги от супермаркета до пункта выдачи, скорость Васи без груза, скорость Васи с продуктами либо посылкой, скорость Васи с продуктами и посылкой (
1 ≤ a,b,c ≤ 100; 1 ≤ v2 ≤ v1 ≤ v0 ≤ 100

Идея решения: хотелось универсальное решение, которое можно было бы легко расширить. Например, добавить ещё локации или задания. Или, возможность сбрасывать груз не только дома.
Поэтому, будем проверять все возможные варианты, и затем выбирать вариант с минимальным временем
Другими словами, нужно выполнить обход дерева возможных маршрутов. Каждый узел может породить до трёх веток: переместиться в одну из двух оставшихся локаций или выполнить действие с грузом (взять/выгрузить)
Проблема: в этом дереве будут попадаться бессмысленные пути. Например, Вася бесконечно ходит по кругу между пунктами и не берёт груз. Такие ветки будем принудительно отсекать после maxStep шагов
Реализация: каждая новая ветка - отдельная горутина. Если цель достигнута (оба груза в статусе "доставлены") - результат в виде затраченного времени скидывается в канал. Управление пулом горутин через sync.WaitGroup.

Примеры (ввод -> результат)
1 2 2 10 10 10 -> 0.500000000000000
4 1 2 5 5 5    -> 1.200000000000000
2 3 4 7 6 5    -> 1.495238095238095
1 6 3 7 6 5    -> 1.271428571428571
2 3 4 10 9 2   -> 1.055555555555556

*/

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	//"time"
)

const (
	ChargoWait      = iota // груз ещё не начал обрабатываться
	ChargoLoaded           // груз взят Васей, но ещё не доставлен домой
	ChargoDelivered        // груз доставлен домой
)

// эти две переменные заполним из входных данных
var (
	speeds     []float64
	distancies map[string]float64
)

const (
	// максимальное количество шагов
	// чтобы обрывать обход дерева на заведомо неоптимальных маршрутах
	// можно прикинуть: работа с грузом это 4 команды (2 раза взять и 2 раза выгрузить)
	// перемещения - это 4 команды если по кругу (вышли из дома, посетили магазин, потом пвз (или наоборот), вернулись домой)
	// либо максимум 5 (если возвращаться домой через другой пункт, либо же сходить в магазин, вернуться домой, сходить в пвз)
	// итого, лог должен быть не длинее 9 команд
	// более длинные варианты не будут оптимальными
	maxSteps = 9
	// количество грузов
	cargoCount = 2
)

// point - это одна из точек: дом, магазин, пвз
type point struct {
	name       string
	directions []string // куда можно пойти из данной точки
	act        string   // какое действие можно совершить
}

// задаём поинты
var points = []*point{
	{
		name:       "home",
		act:        "drop",
		directions: []string{"shop", "pvz"},
	},
	{
		name:       "shop",
		act:        "food",
		directions: []string{"home", "pvz"},
	},
	{
		name:       "pvz",
		act:        "post",
		directions: []string{"shop", "home"},
	},
}

// главный объект с логом действий
type vasya struct {
	log    []string
	cargos map[string]int // ключ - название груза, значение - одна из констант Cargo*
}

func newVasya() *vasya {
	v := &vasya{
		cargos: make(map[string]int, cargoCount),
	}

	return v
}

// копирование объекта Васи
// нужно при передаче на следующий шаг при обходе дерева,
// чтобы несколько разных горутин не начали работать с одним и тем же объектом
func (v *vasya) copy() *vasya {
	newV := newVasya()
	newV.log = make([]string, len(v.log), len(v.log)+1)
	copy(newV.log, v.log)
	for k, v := range v.cargos {
		newV.cargos[k] = v
	}

	return newV
}

// сколько груза сейчас несёт Вася
func (v *vasya) charge() int {
	result := 0
	for _, cargo := range v.cargos {
		if cargo == ChargoLoaded {
			result++
		}
	}

	return result
}

// доставлены ли все грузы?
func (v *vasya) isFinished() bool {
	if len(v.cargos) < cargoCount {
		return false
	}
	for _, cargo := range v.cargos {
		if cargo != ChargoDelivered {
			return false
		}
	}

	return true
}

// Вася сбрасывает груз дома
func (v *vasya) drop() {
	for k, val := range v.cargos {
		if val == ChargoLoaded {
			v.cargos[k] = ChargoDelivered
			v.log = append(v.log, "drop")
		}
	}
}

// нужно ли Васе взять этот груз?
func (v *vasya) need(name string) bool {
	return v.cargos[name] == ChargoWait
}

// Вася берёт груз
func (v *vasya) take(name string) {
	v.log = append(v.log, name)
	v.cargos[name] = 1
}

// Вася осуществляет переход в другую точку
func (v *vasya) move(name string) {
	v.log = append(v.log, name)
}

// возвращает расстояние между точками
func getDistance(p1, p2 string) float64 {
	if w, ok := distancies[fmt.Sprintf("%s-%s", p1, p2)]; ok {
		return w
	}
	if w, ok := distancies[fmt.Sprintf("%s-%s", p2, p1)]; ok {
		return w
	}

	panic("way not found: " + p1 + " - " + p2)
}

// возвращает ссылку на точку по её имени
func getPointByName(name string) *point {
	for _, p := range points {
		if p.name == name {
			return p
		}
	}

	return nil
}

// возвращает ссылку на точку по возможному действию
func getPointByAct(act string) *point {
	for _, p := range points {
		if p.act == act {
			return p
		}
	}

	return nil
}

// главная функция обхода дерева
// 1) применяет текущее действие, которое передано в command
// 2) определяет следующие возможные действия. для каждого запускает новый экземпляр step
// 3) в случае завершения обхода скидывает результат в канал
func (v *vasya) step(wg *sync.WaitGroup, ch chan<- float64, command string) {
	defer wg.Done()
	// защита от бесконечного цикла
	if len(v.log) > maxSteps {
		// не скидываем в канал этот результат, т.к. цель не достигнута
		return
	}

	// смотрим, что за command у нас: переход в новый point или же взятие/сброс груза
	curPoint := getPointByName(command)
	if curPoint == nil { // command - не имя точки, значит, работа с грузом
		if command == "drop" {
			v.drop()
			// возможно, все грузы уже доставлены
			if v.isFinished() {
				// только теперь считаем затраченное время и отправляем в канал
				ch <- calcTime(v.log)
				return
			}
		} else {
			// методом исключения, текущая команда - взять груз
			v.take(command)
		}
	} else {
		// был совершён переход в новую точку
		v.move(command)
	}

	// теперь нам нужно запланировать следующее действие
	// может быть несколько вариантов, тогда здесь идёт разделение на несколько веток

	// сначала поймём, где мы сейчас находимся
	if curPoint == nil {
		curPoint = getPointByAct(command)
	}

	// проверка, которая немного сократит дерево
	// если есть возможность сбросить груз, надо это делать. это в любом случае оптимально
	if curPoint.act == "drop" && v.charge() > 0 {
		wg.Add(1)
		go v.step(wg, ch, "drop") // тут одна ветка, можно не копировать васю
		return
	}

	// теперь проверяем, можно ли выполнить действие в текущей точке
	// два условия на действие:
	// 1) действие != drop - его возможность проверили выше
	// 2) действие необходимо (т.е. данный груз не забрали ранее или не несём сейчас)
	if curPoint.act != "drop" && v.need(curPoint.act) {
		// перед запуском новой горутины нужно скопировать васю
		// нельзя допускать, чтобы две горутины работали одновременно с одним экземпляром vasya
		vCopy := v.copy()
		wg.Add(1)
		go vCopy.step(wg, ch, curPoint.act)
	}

	// теперь посмотрим, куда можем пойти
	for _, direction := range curPoint.directions {
		// ещё один способ отсечь неоптимальные ветки:
		// не возвращаемся назад в ту точку, откуда пришли
		// если не произвели никаких действий с грузом
		if len(v.log) > 1 && v.log[len(v.log)-2] == direction {
			continue
		}

		vCopy := v.copy()
		wg.Add(1)
		go vCopy.step(wg, ch, direction)
	}
}

func calcTime(log []string) float64 {
	totalTime := float64(0)
	charge := 0 // сколько груза несём в данный момент: 0, 1, 2
	for i := range log {
		p1 := getPointByName(log[i])
		if p1 == nil {
			// работа с грузом
			if log[i] == "drop" {
				charge--
			} else {
				charge++
			}
			continue
		}
		// ищем по логу предыдущую точку, откуда перешли в текущую
		// она не обязательно с индексом i-1 - там может быть действие с грузом
		// предыдущей точки может и не быть, если мы только что стартовали
		for j := i - 1; j >= 0; j-- {
			p2 := getPointByName(log[j])
			if p2 != nil {
				distance := getDistance(p1.name, p2.name)
				speed := speeds[charge]
				totalTime += distance / speed
				break
			}
		}
	}

	return totalTime
}

// ожидает ввода через пробел 6 целых чисел: три расстояния, три скорости
func inputParams() {
	fmt.Println("input params format: a b c v0 v1 v2")
	reader := bufio.NewReaderSize(os.Stdin, 1<<20)
	line, _ := reader.ReadString('\n')
	itemsStr := strings.Split(line, " ")
	if len(itemsStr) != 6 {
		panic("expect 6 figures!")
	}
	itemsInt := make([]int, 6)
	for i := range itemsStr {
		var err error
		itemsInt[i], err = strconv.Atoi(strings.TrimSpace(itemsStr[i]))
		if err != nil {
			panic("can't convert value: " + itemsStr[i])
		}

	}

	distancies = map[string]float64{
		"home-shop": float64(itemsInt[0]),
		"home-pvz":  float64(itemsInt[1]),
		"shop-pvz":  float64(itemsInt[2]),
	}

	speeds = []float64{
		float64(itemsInt[3]),
		float64(itemsInt[4]),
		float64(itemsInt[5]),
	}
}

func main() {
	inputParams()
	var wg sync.WaitGroup
	ch := make(chan float64)

	go func(ch chan<- float64) {
		wg.Add(1)
		go newVasya().step(&wg, ch, "home") // стартуем из точки home
		wg.Wait()                           // ждём обхода всех веток и закрываем канал
		close(ch)                           // закрытие канала закончит цикл по range ch в горутине main ниже
	}(ch)

	var bestTime float64
	for tm := range ch {
		if bestTime == 0 || tm < bestTime {
			bestTime = tm
		}
	}
	fmt.Println(bestTime)
}
